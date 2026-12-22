package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/tests"
)

const syncPath = "/api/health-connect/records"

func writeToken(t *testing.T, client *laraveltest.Client) (string, int64) {
	t.Helper()
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Vitals for Android", "dev.dvjn.vitals:/oauth")
	browser := client.ActingAs(&user)
	path := "/oauth/authorize?response_type=code&client_id=" + clientID +
		"&redirect_uri=dev.dvjn.vitals%3A%2Foauth&code_challenge=" + challengeOf(verifier) +
		"&code_challenge_method=S256&scope=health%3Awrite"
	request := browser.Get(path).AssertInertia("OAuth/Authorize").AssertProp("target", "dev.dvjn.vitals:").Prop[string]("request")
	res := browser.WithoutRedirects().Post("/oauth/authorize", map[string][]string{"request": {request}, "allow": {"1"}}).AssertFound()
	u, err := url.Parse(res.Header.Get("Location"))
	if err != nil || u.Scheme != "dev.dvjn.vitals" {
		t.Fatalf("redirected to %q", res.Header.Get("Location"))
	}
	return exchangeAt(t, client, clientID, u.Query().Get("code"), "dev.dvjn.vitals:/oauth")["access_token"].(string), user.ID
}

func sync(client *laraveltest.Client, token string, batch map[string]any) *webtest.Response {
	return client.NewBrowser().WithToken(token).PostJSON(syncPath, batch)
}

func heartRate(id, at string, bpm int) map[string]any {
	return map[string]any{"kind": "heart_rate", "id": id, "recorded_at": at, "record": map[string]any{
		"startTime": at, "endTime": at,
		"samples":  []map[string]any{{"time": at, "beatsPerMinute": bpm}},
		"metadata": map[string]any{"id": id, "dataOrigin": "com.example.watch"},
	}}
}

func assertCounts(t *testing.T, res *webtest.Response, created, changed, unchanged, deleted int) {
	t.Helper()
	got := res.AssertOK().JSON[map[string]int]()
	want := map[string]int{"created": created, "changed": changed, "unchanged": unchanged, "deleted": deleted}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("counts = %v, want %v", got, want)
	}
}

func TestSyncStoresHealthConnectRecordsIdempotently(t *testing.T) {
	client := tests.New(t)
	token, userID := writeToken(t, client)
	batch := map[string]any{"records": []any{
		heartRate("hc-1", "2026-03-01T08:00:00Z", 61),
		heartRate("hc-2", "2026-03-01T08:05:00Z", 64),
		map[string]any{"kind": "steps", "id": "st-1", "recorded_at": "2026-03-01T08:00:00+01:00", "record": map[string]any{"count": 120}},
	}}

	assertCounts(t, sync(client, token, batch), 3, 0, 0, 0)
	assertCounts(t, sync(client, token, batch), 0, 0, 3, 0)
	client.AssertDatabaseCount("raw_records", 3)
	client.AssertDatabaseHas("raw_records", db.Values{
		"user_id": userID, "source": "health_connect", "kind": "heart_rate", "external_id": "hc-1", "revision": 1,
	})

	changed := map[string]any{"records": []any{heartRate("hc-1", "2026-03-01T08:00:00Z", 62)}}
	assertCounts(t, sync(client, token, changed), 0, 1, 0, 0)
	client.AssertDatabaseHas("raw_records", db.Values{"external_id": "hc-1", "revision": 2})
}

func TestSyncTurnsDeletionsIntoTombstones(t *testing.T) {
	client := tests.New(t)
	token, _ := writeToken(t, client)
	assertCounts(t, sync(client, token, map[string]any{"records": []any{heartRate("hc-1", "2026-03-01T08:00:00Z", 61)}}), 1, 0, 0, 0)

	deletions := map[string]any{"deleted": []any{
		map[string]any{"kind": "heart_rate", "id": "hc-1"},
		map[string]any{"kind": "heart_rate", "id": "never-synced"},
	}}
	assertCounts(t, sync(client, token, deletions), 0, 0, 1, 1)
	assertCounts(t, sync(client, token, deletions), 0, 0, 2, 0)
	client.AssertDatabaseHas("raw_records", db.Values{
		"external_id": "hc-1", "revision": 2, "deleted": true, "recorded_at": time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC),
	})
	client.AssertDatabaseMissing("raw_records", db.Values{"external_id": "never-synced"})
}

func TestSyncRefusesAnInvalidBatch(t *testing.T) {
	client := tests.New(t)
	token, _ := writeToken(t, client)

	sync(client, token, map[string]any{"records": []any{
		map[string]any{"kind": "HeartRate", "id": "", "recorded_at": "yesterday", "record": []int{1}},
	}}).AssertUnprocessable().AssertInvalid("records.0.kind", "records.0.id", "records.0.recorded_at", "records.0.record")

	tooMany := make([]any, 5001)
	for i := range tooMany {
		tooMany[i] = map[string]any{"kind": "steps", "id": fmt.Sprint(i)}
	}
	sync(client, token, map[string]any{"deleted": tooMany}).AssertUnprocessable().AssertInvalid("records")
	client.AssertDatabaseCount("raw_records", 0)
}

func TestSyncTakesABatchOfThousands(t *testing.T) {
	client := tests.New(t)
	token, _ := writeToken(t, client)
	records := make([]any, 5000)
	for i := range records {
		records[i] = heartRate(fmt.Sprintf("hc-%d", i), fmt.Sprintf("2026-03-01T%02d:%02d:00Z", i/60%24, i%60), 60+i%40)
	}

	assertCounts(t, sync(client, token, map[string]any{"records": records}), 5000, 0, 0, 0)
	assertCounts(t, sync(client, token, map[string]any{"records": records}), 0, 0, 5000, 0)
}

func TestSyncNeedsAWriteToken(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	readOnly := authorized(t, client.ActingAs(&user), clientID, "health:read")["access_token"].(string)

	client.NewBrowser().PostJSON(syncPath, map[string]any{}).AssertUnauthorized()
	sync(client, readOnly, map[string]any{}).AssertStatus(http.StatusForbidden).
		AssertHeaderContains("WWW-Authenticate", `error="insufficient_scope"`)
}
