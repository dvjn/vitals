package feature_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/archives"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/stopping"
	"app/tests"
)

// longTakeout holds a little over two batches of records, with repeated
// rows, rows of one time, skipped entries and an unreadable activity file
// throughout, and an activity file before and after the first batch.
func longTakeout(t *testing.T) []byte {
	t.Helper()
	month := func(name string, from, rows int) entry {
		var csv strings.Builder
		csv.WriteString("timestamp,beats per minute,data source\n")
		start := time.Date(2026, 1, 1, 0, 0, from, 0, time.UTC)
		for i := range rows {
			at := start.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
			fmt.Fprintf(&csv, "%s,%d,watch\n", at, 60+i%40)
			switch {
			case i%1000 == 1:
				fmt.Fprintf(&csv, "%s,%d,watch\n", at, 60+i%40)
			case i%1000 == 2:
				fmt.Fprintf(&csv, "%s,190,watch\n", at)
			}
		}
		return entry{"Takeout/Google Health/Physical Activity/" + name, csv.String()}
	}
	return zipOf(t,
		entry{"Takeout/readme.txt", "skipped"},
		entry{"Takeout/Fit/Activities/a.tcx", "not a tcx file"},
		month("heart_rate_2026-01-01.csv", 0, 4000),
		entry{"Takeout/notes.txt", "skipped"},
		month("heart_rate_2026-02-01.csv", 3990, 7000),
		entry{"Takeout/Fit/Activities/b.tcx", "nor this"},
		entry{"Takeout/last.txt", "skipped"},
	)
}

func longImport(t *testing.T, client *laraveltest.Client, content []byte) models.Import {
	t.Helper()
	user := client.Create(factories.User)
	imp := importIn(t, client, user.ID, archives.Takeout, models.ImportQueued)
	if err := storage.Put(client.Context(), imp.Path+"/0/a.zip", content); err != nil {
		t.Fatal(err)
	}
	return imp
}

func reread(t *testing.T, client *laraveltest.Client, imp models.Import) models.Import {
	t.Helper()
	imp, err := model.Find[models.Import](client.Context(), imp.ID)
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

// failAfter makes the raw store refuse the import's records once it holds n
// of them, and heal undoes it.
func failAfter(t *testing.T, client *laraveltest.Client, imp models.Import, n int) (heal func()) {
	t.Helper()
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(client.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(fmt.Sprintf(`create function refuse_records() returns trigger language plpgsql as $$ begin
		if (select count(*) from raw_records where user_id = %d) > %d then raise exception 'disk is full'; end if; return null; end $$`, imp.UserID, n))
	exec("create trigger refuse after insert on raw_records for each statement execute function refuse_records()")
	return func() {
		exec("drop trigger refuse on raw_records")
		exec("drop function refuse_records()")
	}
}

// assertReadWhole checks that the import ended as one read in one go did.
func assertReadWhole(t *testing.T, client *laraveltest.Client, imp models.Import, content []byte) {
	t.Helper()
	whole := longImport(t, client, content)
	client.Attempt(jobs.RunImport{ImportID: whole.ID}).AssertSucceeded()
	got, want := reread(t, client, imp), reread(t, client, whole)
	counts := func(i models.Import) [8]int {
		stored, err := db.Table("raw_records").WhereEq("user_id", i.UserID).Count(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return [8]int{i.Created, i.Updated, i.Deleted, i.Unchanged, i.Skipped, i.Unreadable, int(i.Position), int(stored)}
	}
	if got.Status != models.ImportDone || counts(got) != counts(want) || got.Checksum != want.Checksum {
		t.Errorf("import = %s %v, want done %v", got.Status, counts(got), counts(want))
	}
	if want.Created < 10000 || want.Unchanged == 0 || want.Skipped != 3 || want.Unreadable != 2 {
		t.Errorf("the whole import = %+v", want)
	}
	if exists, err := storage.DirectoryExists(client.Context(), got.Path); err != nil || exists {
		t.Errorf("uploads exist = %v, %v; want them deleted", exists, err)
	}
}

func TestAnImportGoesOnFromWhereItStopped(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	content := longTakeout(t)
	imp := longImport(t, client, content)
	heal := failAfter(t, client, imp, 6000)

	client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertFailed()
	partway := reread(t, client, imp)
	if partway.Status != models.ImportRunning || partway.Position != 5000 || partway.Error != nil {
		t.Fatalf("import = %+v, want it running at 5000 records", partway)
	}
	heal()

	// A worker told to stop leaves it where it was, on the queue.
	stop := make(chan struct{})
	close(stop)
	if err := archives.Run(stopping.With(client.Context(), stop), &partway); !errors.Is(err, archives.ErrStopped) {
		t.Fatalf("error = %v, want ErrStopped", err)
	}
	stopped := reread(t, client, imp)
	if stopped.Status != models.ImportQueued || stopped.Position != 5000 || stopped.Created != partway.Created {
		t.Fatalf("import = %+v, want it queued at 5000 records", stopped)
	}

	client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertSucceeded()
	assertReadWhole(t, client, imp, content)
}

func TestAnImportReadOtherwiseThanBeforeStartsOver(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	imp := longImport(t, client, longTakeout(t))
	heal := failAfter(t, client, imp, 6000)
	client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertFailed()
	heal()
	if _, err := db.Table("imports").WhereEq("id", imp.ID).Update(client.Context(), db.Values{"checksum": 1}); err != nil {
		t.Fatal(err)
	}

	client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertSucceeded()
	got := reread(t, client, imp)
	if got.Status != models.ImportDone || got.Unchanged < 5000 || got.Skipped != 3 || got.Unreadable != 2 {
		t.Errorf("import = %+v, want it read from the start", got)
	}
	client.AssertDatabaseCount("raw_records", int(got.Position))
}

func TestARunThatLostItsImportStoresNothing(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	content := longTakeout(t)
	imp := longImport(t, client, content)
	// Another run takes the import as this one stores its second batch.
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(client.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`create function take_import() returns trigger language plpgsql as $$ begin
		update imports set reader = 'another' where position = 5000; return null; end $$`)
	exec("create trigger taken after insert on raw_records for each statement execute function take_import()")
	if err := archives.Run(client.Context(), &imp); err != nil {
		t.Fatal(err)
	}
	exec("drop trigger taken on raw_records")

	if got := reread(t, client, imp); got.Status != models.ImportRunning || got.Position != 5000 {
		t.Errorf("import = %+v, want it left running at 5000 records", got)
	}
	client.AssertDatabaseCount("raw_records", 5000)
	if exists, err := storage.DirectoryExists(client.Context(), imp.Path); err != nil || !exists {
		t.Errorf("uploads exist = %v, %v; want them kept", exists, err)
	}

	client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertSucceeded()
	assertReadWhole(t, client, imp, content)
}

func TestAnImportThatNeverMovesFailsInPlainWords(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	imp := longImport(t, client, longTakeout(t))
	defer failAfter(t, client, imp, 0)()

	for range 3 {
		client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertFailed()
	}
	client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertSucceeded()

	got := reread(t, client, imp)
	if got.Status != models.ImportFailed || got.Error == nil || *got.Error != "Something went wrong on the server. Upload it again." {
		t.Errorf("import = %+v, error %v", got, got.Error)
	}
	if exists, err := storage.DirectoryExists(client.Context(), imp.Path); err != nil || exists {
		t.Errorf("uploads exist = %v, %v; want them deleted", exists, err)
	}
}

func TestADamagedArchiveSaysSo(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	content := longTakeout(t)
	for i := 20000; i < 20100; i++ {
		content[i] ^= 0xff
	}
	for name, upload := range map[string][]byte{
		"The archive is damaged. Download it from the source again, then upload it.": content,
		"a.zip isn't a readable zip archive.":                                        content[:len(content)/2],
	} {
		imp := longImport(t, client, upload)
		client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertSucceeded()
		if got := reread(t, client, imp); got.Status != models.ImportFailed || got.Error == nil || *got.Error != name {
			t.Errorf("import = %+v, error %v; want %q", got, got.Error, name)
		}
	}
}
