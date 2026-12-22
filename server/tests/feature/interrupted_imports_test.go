package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/archives"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

func runningImport(t *testing.T, client *laraveltest.Client, path string, lastMoved time.Duration) models.Import {
	t.Helper()

	user := client.Create(factories.User)
	if err := storage.Put(client.Context(), path+"/0/a.zip", []byte("zip")); err != nil {
		t.Fatal(err)
	}
	moved := date.Now(client.Context()).Add(-lastMoved)
	imp := models.Import{UserID: user.ID, Kind: "strava", Name: "a.zip", Path: path, Status: models.ImportRunning, UpdatedAt: moved}
	if err := model.Create(client.Context(), &imp); err != nil {
		t.Fatal(err)
	}
	return imp
}

func TestAnImportThatStoppedMovingFailsAsInterrupted(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	stalled := runningImport(t, client, "imports/stalled", time.Hour)
	moving := runningImport(t, client, "imports/moving", time.Minute)

	if err := archives.FailInterrupted(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseHas("imports", db.Values{"id": stalled.ID, "status": models.ImportFailed, "error": archives.Interrupted})
	client.AssertDatabaseHas("imports", db.Values{"id": moving.ID, "status": models.ImportRunning})
	for path, kept := range map[string]bool{stalled.Path: false, moving.Path: true} {
		exists, err := storage.DirectoryExists(client.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if exists != kept {
			t.Errorf("%s exists = %v, want %v", path, exists, kept)
		}
	}
}

func TestARetryOfAFinishedImportIsDropped(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	imp := runningImport(t, client, "imports/a", time.Hour)
	if err := archives.FailInterrupted(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertDeleted()
	client.AssertDatabaseHas("imports", db.Values{"id": imp.ID, "status": models.ImportFailed, "error": archives.Interrupted})
}
