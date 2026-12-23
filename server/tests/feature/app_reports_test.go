package feature_test

import (
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

const reportsPath = "/api/diagnostics"

func TestAppReportsAreStoredForTheTokensPersonAndApp(t *testing.T) {
	client := tests.New(t)
	token, userID := writeToken(t, client)
	report := map[string]any{
		"kind": "crash", "message": "java.lang.OutOfMemoryError", "stack": "at dev.dvjn.vitals.sync.HealthSync.run",
		"app":         map[string]any{"version": "0.1.0", "build": "debug"},
		"breadcrumbs": []string{"heart_rate: read page 3"},
	}

	client.NewBrowser().WithToken(token).PostJSON(reportsPath, report).AssertCreated()
	client.AssertDatabaseHas("app_reports", db.Values{"user_id": userID, "kind": "crash"})
	held, err := db.SelectOne[string](client.Context(), `select payload->>'message' from app_reports where user_id = ? and oauth_client_id is not null`, userID)
	if err != nil || held != "java.lang.OutOfMemoryError" {
		t.Fatalf("payload message = %q, %v", held, err)
	}
}

func TestAppReportsRefuseAnUnknownKindAndATooLargeBody(t *testing.T) {
	client := tests.New(t)
	token, _ := writeToken(t, client)
	browser := client.NewBrowser().WithToken(token)

	browser.PostJSON(reportsPath, map[string]any{"kind": "panic"}).AssertUnprocessable().AssertInvalid("kind")
	browser.PostJSON(reportsPath, map[string]any{"kind": "log", "logcat": strings.Repeat("x", 2<<20)}).
		AssertStatus(http.StatusRequestEntityTooLarge)
	client.NewBrowser().PostJSON(reportsPath, map[string]any{"kind": "log"}).AssertUnauthorized()
	client.AssertDatabaseCount("app_reports", 0)
}
