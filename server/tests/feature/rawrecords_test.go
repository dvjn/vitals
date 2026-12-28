package feature_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

func TestStoringRawRecordsCreatesFirstRevisions(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	result := storeRaw(t, client.Context(), user.ID,
		raw("heart_rate", "hr-1", `{"bpm": 61}`),
		raw("heart_rate", "hr-2", `{"bpm": 64}`),
	)

	assertResult(t, result, actions.RawResult{Created: 2})
	client.AssertDatabaseHas("raw_records", db.Values{"source": "google_health", "external_id": "hr-1", "revision": 1})
	client.AssertDatabaseCount("raw_records", 2)
}

func TestStoringRawRecordsIgnoresRepeatedContent(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	storeRaw(t, client.Context(), user.ID, raw("steps", "s-1", `{"count": 120, "unit": "steps"}`))
	result := storeRaw(t, client.Context(), user.ID, raw("steps", "s-1", `{"unit":"steps","count":120}`))

	assertResult(t, result, actions.RawResult{Unchanged: 1})
	client.AssertDatabaseCount("raw_records", 1)
}

func TestStoringRawRecordsAddsARevisionWhenContentChanges(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	storeRaw(t, client.Context(), user.ID, raw("steps", "s-1", `{"count": 120}`))
	result := storeRaw(t, client.Context(), user.ID, raw("steps", "s-1", `{"count": 180}`))

	assertResult(t, result, actions.RawResult{Updated: 1})
	client.AssertDatabaseHas("raw_records", db.Values{"external_id": "s-1", "revision": 2})
}

func TestStoringRawRecordsRecordsDeletionsOfKnownRecords(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	storeRaw(t, client.Context(), user.ID, raw("steps", "s-1", `{"count": 120}`))
	result := storeRaw(t, client.Context(), user.ID,
		actions.RawInput{Kind: "steps", ExternalID: "s-1", Deleted: true},
		actions.RawInput{Kind: "steps", ExternalID: "never-seen", Deleted: true},
	)

	assertResult(t, result, actions.RawResult{Deleted: 1, Unchanged: 1})
	client.AssertDatabaseHas("raw_records", db.Values{"external_id": "s-1", "revision": 2, "deleted": true})
	client.AssertDatabaseMissing("raw_records", db.Values{"external_id": "never-seen"})
}

func TestStoringRawRecordsKeepsLargeIntegersExact(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	storeRaw(t, client.Context(), user.ID, raw("exercise", "e-1", `{"id": 9007199254740993}`))

	row, err := db.SelectOne[struct{ Payload string }](client.Context(), "select payload::text as payload from raw_records")
	if err != nil {
		t.Fatal(err)
	}
	if row.Payload != `{"id": 9007199254740993}` {
		t.Fatalf("payload = %s", row.Payload)
	}
}

func storeRaw(t *testing.T, ctx context.Context, userID int64, records ...actions.RawInput) actions.RawResult {
	t.Helper()

	result, err := actions.StoreRawRecords(ctx, userID, "google_health", records)
	if err != nil {
		t.Fatal(err)
	}

	return result
}

func raw(kind, id, payload string) actions.RawInput {
	recordedAt := time.Date(2026, 12, 20, 7, 15, 0, 0, time.UTC)

	return actions.RawInput{Kind: kind, ExternalID: id, RecordedAt: &recordedAt, Payload: json.RawMessage(payload)}
}

func assertResult(t *testing.T, got, want actions.RawResult) {
	t.Helper()

	if got != want {
		t.Fatalf("result = %+v, want %+v", got, want)
	}
}

func TestStoringRawRecordsComparesARecordWithItsEarlierAppearanceInTheBatch(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	result := storeRaw(t, client.Context(), user.ID,
		raw("steps", "s-1", `{"count": 120}`),
		raw("steps", "s-1", `{"count": 120}`),
		raw("steps", "s-1", `{"count": 180}`),
	)

	assertResult(t, result, actions.RawResult{Created: 1, Unchanged: 1, Updated: 1})
	client.AssertDatabaseHas("raw_records", db.Values{"external_id": "s-1", "revision": 2})
	client.AssertDatabaseCount("raw_records", 2)
}
