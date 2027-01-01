package feature_test

import (
	"bytes"
	"context"
	"net"
	"net/url"
	gosync "sync"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/actions"
	"app/archives"
	"app/connections"
	"app/connections/providers"
	"app/jobs"
	"app/models"
	"app/stopping"
	"app/tests"
)

// lossy is a way to Postgres that can drop a connection once the server has
// committed a change, before the answer arrives.
type lossy struct {
	mu gosync.Mutex
	// marks are the parameters of the statement whose commit's answer is lost.
	marks []byte
	lost  bool
}

// loseAnswerTo loses the answer to the next commit of a statement given the
// text parameters in a row, where an empty one is null.
func (l *lossy) loseAnswerTo(params ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.marks, l.lost = nil, false
	for _, p := range params {
		if p == "" {
			l.marks = append(l.marks, 0xff, 0xff, 0xff, 0xff)
			continue
		}
		l.marks = append(append(l.marks, 0, 0, 0, byte(len(p))), p...)
	}
}

func (l *lossy) assertLost(t *testing.T) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.lost {
		t.Fatal("no answer was lost")
	}
}

func (l *lossy) relay(client, server net.Conn) {
	defer client.Close()
	defer server.Close()
	var marked bool
	go func() {
		defer client.Close()
		defer server.Close()
		buf := make([]byte, 64<<10)
		for {
			n, err := client.Read(buf)
			if err != nil {
				return
			}
			l.mu.Lock()
			if l.marks != nil && bytes.Contains(buf[:n], l.marks) {
				marked, l.marks = true, nil
			}
			l.mu.Unlock()
			if _, err := server.Write(buf[:n]); err != nil {
				return
			}
		}
	}()
	buf := make([]byte, 64<<10)
	for {
		n, err := server.Read(buf)
		if err != nil {
			return
		}
		l.mu.Lock()
		// Ready for a query, and in no transaction: what it ran is committed.
		lose := marked && bytes.Contains(buf[:n], []byte("Z\x00\x00\x00\x05I"))
		l.lost = l.lost || lose
		l.mu.Unlock()
		if lose {
			return
		}
		if _, err := client.Write(buf[:n]); err != nil {
			return
		}
	}
}

// overLossy is the client's context with its test database reached through a
// lossy connection and outside the test's transaction, and a person there,
// deleted with all of theirs when the test ends.
func overLossy(t *testing.T, client *laraveltest.Client) (context.Context, *lossy, *models.User) {
	t.Helper()
	name, err := db.SelectOne[string](client.Context(), "select current_database()")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(config.ReadTestingEnv(config.Root()).String("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	upstream := u.Host
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	l := &lossy{}
	go func() {
		for {
			from, err := listener.Accept()
			if err != nil {
				return
			}
			to, err := net.Dial("tcp", upstream)
			if err != nil {
				_ = from.Close()
				continue
			}
			go l.relay(from, to)
		}
	}()

	u.Host, u.Path = listener.Addr().String(), "/"+name
	conn, err := db.Open(db.Config{URL: u.String()}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := conn.Context(client.Context())
	user, err := actions.CreateUser(ctx, "Ada", "lossy@example.com", "", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := model.Delete(conn.Context(context.WithoutCancel(ctx)), user); err != nil {
			t.Error(err)
		}
	})
	return ctx, l, user
}

func lossyImport(t *testing.T, ctx context.Context, user *models.User) *models.Import {
	t.Helper()
	imp := &models.Import{UserID: user.ID, Kind: archives.Strava, Name: "a.zip", Path: "imports/lossy", Status: models.ImportQueued}
	if err := storage.Put(ctx, imp.Path+"/0/a.zip", stravaArchive(t)); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, imp); err != nil {
		t.Fatal(err)
	}
	return imp
}

func TestAnImportWhoseEndWentUnansweredStillDeletesItsUploads(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	ctx, l, user := overLossy(t, client)
	imp := lossyImport(t, ctx, user)
	l.loseAnswerTo(models.ImportDone)

	// The worker runs the job again for as long as it fails.
	job := jobs.RunImport{ImportID: imp.ID}
	if err := job.Handle(ctx); err != nil {
		_ = job.Handle(ctx)
	}
	l.assertLost(t)

	got, err := model.Find[models.Import](ctx, imp.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertImported(t, got, models.ImportDone, 5, 0, 0)
	if exists, err := storage.DirectoryExists(ctx, imp.Path); err != nil || exists {
		t.Errorf("uploads exist = %v, %v; want them deleted", exists, err)
	}
}

func TestAnImportWhoseStopWentUnansweredKeepsItsJob(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	ctx, l, user := overLossy(t, client)
	imp := lossyImport(t, ctx, user)
	stop := make(chan struct{})
	close(stop)
	l.loseAnswerTo("", models.ImportQueued)

	err := archives.Run(stopping.With(ctx, stop), imp)
	l.assertLost(t)
	if err == nil {
		t.Error("the run ended well, which drops the job of an import left queued")
	}
}

func TestASyncWhoseClaimWentUnansweredKeepsItsJob(t *testing.T) {
	client := tests.New(t)
	ctx, l, user := overLossy(t, client)
	id, err := db.SelectOne[int64](ctx, `
		insert into connections (user_id, provider, access_token, scopes, status, cursors, created_at, updated_at)
		values (?, 'google_health', '', '', ?, '{}', now(), now()) returning id`, user.ID, models.ConnectionConnected)
	if err != nil {
		t.Fatal(err)
	}
	l.loseAnswerTo(models.ConnectionRelink)

	_, err = connections.Sync(ctx, providers.Find("google_health"), id)
	l.assertLost(t)
	if err == nil {
		t.Error("the sync ended well without running, which drops its job")
	}
}

func TestAnUploadWhoseImportWentUnansweredIsOneImport(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	ctx, l, user := overLossy(t, client)
	upload := models.Import{UserID: user.ID, Kind: archives.Strava, Name: "a.zip", Path: "imports/lossy"}
	if err := storage.Put(ctx, upload.Path+"/0/a.zip", stravaArchive(t)); err != nil {
		t.Fatal(err)
	}
	l.loseAnswerTo(upload.Name, upload.Path)

	if err := jobs.QueueImport(ctx, upload); err != nil {
		t.Fatal(err)
	}
	l.assertLost(t)

	imports, err := model.Query[models.Import]().WhereEq("user_id", user.ID).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(imports) != 1 {
		t.Fatalf("%d imports, want 1", len(imports))
	}
	assertImported(t, imports[0], models.ImportDone, 5, 0, 0)
}
