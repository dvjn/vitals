package feature_test

import (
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
	"app/tests"
)

func importIn(t *testing.T, client *laraveltest.Client, userID int64, kind, status string) models.Import {
	t.Helper()
	imp := models.Import{UserID: userID, Kind: kind, Name: "a.zip", Path: "imports/" + rowName(t, client), Status: status}
	if err := storage.Put(client.Context(), imp.Path+"/0/a.zip", stravaArchive(t)); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &imp); err != nil {
		t.Fatal(err)
	}
	return imp
}

// rowName is a path of its own for the next import.
func rowName(t *testing.T, client *laraveltest.Client) string {
	t.Helper()
	n, err := model.Query[models.Import]().Count(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return string(rune('a' + n))
}

func assertStatus(t *testing.T, client *laraveltest.Client, imp models.Import, status string) {
	t.Helper()
	client.AssertDatabaseHas("imports", db.Values{"id": imp.ID, "status": status})
}

func TestAnImportWaitsForTheOnesOfItsKindUploadedBeforeIt(t *testing.T) {
	for _, status := range []string{models.ImportQueued, models.ImportRunning} {
		client := tests.New(t, laraveltest.FakeDisk())
		user := client.Create(factories.User)
		first := importIn(t, client, user.ID, "strava", status)
		second := importIn(t, client, user.ID, "strava", models.ImportQueued)

		client.Attempt(jobs.RunImport{ImportID: second.ID}).AssertReleasedAfter(15 * time.Second)
		assertStatus(t, client, second, models.ImportQueued)

		if err := model.Update(client.Context(), &first, db.Values{"status": models.ImportDone}); err != nil {
			t.Fatal(err)
		}
		client.Attempt(jobs.RunImport{ImportID: second.ID}).AssertSucceeded()
		assertStatus(t, client, second, models.ImportDone)
	}
}

func TestAnImportRunsBesideOthersOfAnotherKindOrPerson(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	other := client.Create(factories.User)
	importIn(t, client, user.ID, "google-takeout", models.ImportRunning)
	importIn(t, client, other.ID, "strava", models.ImportRunning)
	imp := importIn(t, client, user.ID, "strava", models.ImportQueued)
	importIn(t, client, user.ID, "strava", models.ImportQueued)

	client.Attempt(jobs.RunImport{ImportID: imp.ID}).AssertSucceeded()
	assertStatus(t, client, imp, models.ImportDone)
}

func TestAQueuedImportThatLostItsJobFails(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	lost := importIn(t, client, user.ID, "strava", models.ImportQueued)
	client.Travel(archives.KeptFor + time.Minute)
	waiting := importIn(t, client, user.ID, "strava", models.ImportQueued)

	if err := archives.FailInterrupted(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("imports", db.Values{"id": lost.ID, "status": models.ImportFailed, "error": archives.Interrupted})
	assertStatus(t, client, waiting, models.ImportQueued)
}

func TestAFailedJobFailsAnImportNotFinished(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user := client.Create(factories.User)
	done := importIn(t, client, user.ID, "strava", models.ImportDone)
	queued := importIn(t, client, user.ID, "strava", models.ImportQueued)

	for _, imp := range []models.Import{done, queued} {
		if err := (jobs.RunImport{ImportID: imp.ID}).Failed(client.Context(), nil); err != nil {
			t.Fatal(err)
		}
	}
	assertStatus(t, client, done, models.ImportDone)
	assertStatus(t, client, queued, models.ImportFailed)
	if exists, err := storage.DirectoryExists(client.Context(), queued.Path); err != nil || exists {
		t.Errorf("uploads exist = %v, %v; want them deleted", exists, err)
	}
}
