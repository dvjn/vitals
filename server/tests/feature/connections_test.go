package feature_test

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/connections"
	"app/connections/providers"
	"app/database/factories"
	"app/dev/mockgooglehealth"
	"app/jobs"
	"app/models"
	"app/services"
	"app/stopping"
	"app/tests"
)

const googleCallback = "http://localhost:8000/connections/google_health/callback"

// startMockGoogleHealth starts a stand-in for Google's OAuth and Health API
// endpoints, and the app configured to use it.
func startMockGoogleHealth(t *testing.T) (*mockgooglehealth.Server, *laraveltest.Client) {
	t.Helper()
	google := mockgooglehealth.New(mockgooglehealth.Config{
		ClientID: "vitals-test", ClientSecret: "local-test", RedirectURI: googleCallback,
	})
	google.EveryDaysZones = false
	server := httptest.NewServer(google.Handler())
	t.Cleanup(server.Close)
	client := tests.New(t, laraveltest.Env(map[string]string{
		"GOOGLE_HEALTH_CLIENT_ID":     "vitals-test",
		"GOOGLE_HEALTH_CLIENT_SECRET": "local-test",
		"GOOGLE_HEALTH_AUTH_URL":      server.URL + "/o/oauth2/v2/auth",
		"GOOGLE_HEALTH_TOKEN_URL":     server.URL + "/token",
		"GOOGLE_HEALTH_REVOKE_URL":    server.URL + "/revoke",
		"GOOGLE_HEALTH_API_URL":       server.URL,
	}))
	env := &services.From(client.Context()).GoogleHealth
	env.Pace, env.Backoff = 0, time.Millisecond
	return google, client
}

// linkGoogle starts linking as the browser's person, lets the stand-in
// approve, and returns the callback's redirect back.
func linkGoogle(t *testing.T, browser *laraveltest.Client, returnTo string) string {
	t.Helper()
	path := "/connections/google_health/link"
	if returnTo != "" {
		path += "?" + url.Values{"return_to": {returnTo}}.Encode()
	}
	start := browser.WithoutRedirects().Get(path).AssertFound().Header.Get("Location")
	consent, err := url.Parse(start)
	if err != nil {
		t.Fatal(err)
	}
	q := consent.Query()
	if q.Get("access_type") != "offline" || q.Get("prompt") != "consent" || q.Get("code_challenge_method") != "S256" ||
		!strings.Contains(q.Get("scope"), "googlehealth.sleep.readonly") {
		t.Fatalf("authorization request = %s", start)
	}

	res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Get(start)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	callback, err := url.Parse(res.Header.Get("Location"))
	if err != nil || callback.String()[:len(googleCallback)] != googleCallback {
		t.Fatalf("the provider redirected to %q", res.Header.Get("Location"))
	}
	return browser.WithoutRedirects().Get(callback.RequestURI()).AssertFound().Header.Get("Location")
}

func seedGoogle(google *mockgooglehealth.Server, now time.Time) {
	google.Mu.Lock()
	defer google.Mu.Unlock()
	google.Points["heart-rate"] = []map[string]any{
		mockgooglehealth.HeartRate(now.Add(-time.Hour), 61),
		mockgooglehealth.HeartRate(now.Add(-26*time.Hour), 58),
		// Older than a window, past a gap of months.
		mockgooglehealth.HeartRate(now.AddDate(0, -5, 0), 66),
	}
	google.Points["steps"] = []map[string]any{
		mockgooglehealth.Steps(now.Add(-2*time.Hour), 40),
		mockgooglehealth.Steps(now.AddDate(-2, 0, 0), 12),
	}
	google.Points["daily-resting-heart-rate"] = []map[string]any{
		mockgooglehealth.DailyRestingHeartRate(now.AddDate(0, 0, -1), 54),
		mockgooglehealth.DailyRestingHeartRate(now.AddDate(-1, -6, 0), 57),
	}
	google.Points["sleep"] = []map[string]any{
		mockgooglehealth.Sleep("night-1", now.Add(-20*time.Hour), now.Add(-12*time.Hour)),
		mockgooglehealth.Sleep("night-400", now.AddDate(0, 0, -400), now.AddDate(0, 0, -400).Add(7*time.Hour)),
	}
}

func connectionOf(t *testing.T, client *laraveltest.Client, userID int64) models.Connection {
	t.Helper()
	conn, err := model.Query[models.Connection]().WhereEq("user_id", userID).WhereEq("provider", "google_health").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func googleRecords(t *testing.T, client *laraveltest.Client, kind string) int {
	t.Helper()
	n, err := db.SelectOne[int](client.Context(), "select count(distinct external_id) from raw_records where source = 'google_health' and kind = ?", kind)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTheConnectionsPageHintsAdminsWhenNothingIsConfigured(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	person := client.Create(factories.User)

	client.ActingAs(&admin).Get("/account/connections").AssertOK().AssertInertia("Account/Connections").
		AssertProp("connections", []any{}).
		AssertProp("setup.0.name", "Google Health").
		AssertProp("setup.0.redirect_uri", googleCallback)
	client.ActingAs(&person).Get("/account/connections").AssertOK().AssertPropMissing("setup")
	client.ActingAs(&person).Get("/connections/google_health/link").AssertNotFound()
}

func TestLinkingGoogleHealthKeepsItsTokensAndSyncsItsHistory(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	browser := client.ActingAs(&user)
	seedGoogle(google, client.Now())

	browser.Get("/account/connections").AssertOK().
		AssertProp("connections.0.provider", "google_health").
		AssertProp("connections.0.connected", false).
		AssertPropMissing("setup")

	back := linkGoogle(t, browser, "")
	if back != "/account/connections?provider=google_health&result=connected" {
		t.Fatalf("sent back to %q", back)
	}
	conn := connectionOf(t, client, user.ID)
	if conn.Status != models.ConnectionConnected || conn.ProviderUserID == nil || *conn.ProviderUserID != mockgooglehealth.HealthUserID ||
		conn.RefreshToken == nil || conn.LastSyncAt == nil || conn.LastError != nil {
		t.Fatalf("connection = %+v", conn)
	}
	stored, err := db.Table("connections").WhereEq("id", conn.ID).Value[string](client.Context(), "access_token")
	if err != nil || strings.HasPrefix(stored, "ya29.") {
		t.Fatalf("the access token is stored as %q", stored)
	}

	for kind, want := range map[string]int{"heart_rate": 3, "steps": 2, "daily_resting_heart_rate": 2, "sleep": 2} {
		if got := googleRecords(t, client, kind); got != want {
			t.Errorf("%s: %d records, want %d", kind, got, want)
		}
	}
	client.AssertDatabaseHas("raw_records", db.Values{
		"user_id": user.ID, "source": "google_health", "kind": "sleep", "external_id": "night-400", "revision": 1,
	})
	browser.Get(back).AssertOK().
		AssertProp("connections.0.status", "connected").
		AssertProp("connections.0.syncing", false).
		AssertProp("result", map[string]any{"provider": "Google Health", "result": "connected"})
}

func TestSyncingAgainChangesNothing(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	seedGoogle(google, client.Now())
	linkGoogle(t, client.ActingAs(&user), "")
	conn := connectionOf(t, client, user.ID)
	client.AssertDatabaseCount("raw_records", 9)

	google.Mu.Lock()
	requests := google.Requests["/v4/users/me/dataTypes/steps/dataPoints"]
	google.Mu.Unlock()
	client.Attempt(jobs.SyncConnection{ConnectionID: conn.ID}).AssertSucceeded()
	client.AssertDatabaseCount("raw_records", 9)

	// History is read once; later syncs read the trailing days.
	google.Mu.Lock()
	defer google.Mu.Unlock()
	if got := google.Requests["/v4/users/me/dataTypes/steps/dataPoints"] - requests; got != 1 {
		t.Fatalf("a later sync made %d steps requests, want 1", got)
	}
}

func TestAChangedPointIsANewRevision(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	now := client.Now()
	seedGoogle(google, now)
	linkGoogle(t, client.ActingAs(&user), "")

	google.Mu.Lock()
	google.Points["heart-rate"][0] = mockgooglehealth.HeartRate(now.Add(-time.Hour), 63)
	google.Mu.Unlock()
	client.Attempt(jobs.SyncConnection{ConnectionID: connectionOf(t, client, user.ID).ID}).AssertSucceeded()

	client.AssertDatabaseCount("raw_records", 10)
	client.AssertDatabaseHas("raw_records", db.Values{"kind": "heart_rate", "revision": 2})
}

func TestReturnToIsOnlyThePageOrTheApp(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	browser := client.ActingAs(&user)
	seedGoogle(google, client.Now())

	for _, target := range []string{"https://evil.example/connections", "//evil.example", "/account", "dev.dvjn.vitals:/elsewhere", "javascript:alert(1)"} {
		browser.Get("/connections/google_health/link?" + url.Values{"return_to": {target}}.Encode()).AssertBadRequest()
	}

	back := linkGoogle(t, browser, "dev.dvjn.vitals:/connections")
	if back != "dev.dvjn.vitals:/connections?provider=google_health&result=connected" {
		t.Fatalf("sent back to %q", back)
	}
}

func TestSigningOutSendsLinkingThroughSignIn(t *testing.T) {
	_, client := startMockGoogleHealth(t)
	client.Create(factories.User)

	client.Get("/connections/google_health/link?return_to=dev.dvjn.vitals%3A%2Fconnections").AssertRedirect("/login")
}

func TestTheCallbackNeedsTheLinkThisSessionStarted(t *testing.T) {
	_, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	browser := client.ActingAs(&user)

	browser.Get("/connections/google_health/callback?code=x&state=unknown").AssertBadRequest()
	browser.WithoutRedirects().Get("/connections/google_health/link").AssertFound()
	browser.Get("/connections/google_health/callback?code=x&state=forged").AssertBadRequest()
	client.AssertDatabaseEmpty("connections")
}

func TestDecliningConsentSendsBackDenied(t *testing.T) {
	_, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	browser := client.ActingAs(&user)

	start, _ := url.Parse(browser.WithoutRedirects().Get("/connections/google_health/link?return_to=dev.dvjn.vitals%3A%2Fconnections").
		AssertFound().Header.Get("Location"))
	browser.WithoutRedirects().Get("/connections/google_health/callback?error=access_denied&state=" + start.Query().Get("state")).
		AssertRedirect("dev.dvjn.vitals:/connections?provider=google_health&result=denied")
	client.AssertDatabaseEmpty("connections")
}

func TestAnAccountNotLinkedToGoogleHealthWaitsForIt(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	browser := client.ActingAs(&user)
	seedGoogle(google, client.Now())
	google.Linked = false

	if back := linkGoogle(t, browser, ""); back != "/account/connections?provider=google_health&result=not_linked" {
		t.Fatalf("sent back to %q", back)
	}
	client.AssertDatabaseHas("connections", db.Values{"user_id": user.ID, "status": "not_linked", "provider_user_id": nil})
	client.AssertDatabaseCount("raw_records", 0)

	browser.Post("/account/connections/google_health/sync", nil)
	conn := connectionOf(t, client, user.ID)
	if conn.Status != models.ConnectionNotLinked || conn.LastError == nil || !strings.Contains(*conn.LastError, "isn't linked") {
		t.Fatalf("connection = %+v", conn)
	}

	google.Mu.Lock()
	google.Linked = true
	google.Mu.Unlock()
	browser.Post("/account/connections/google_health/sync", nil)
	client.AssertDatabaseHas("connections", db.Values{"user_id": user.ID, "status": "connected", "provider_user_id": mockgooglehealth.HealthUserID, "last_error": nil})
	client.AssertDatabaseCount("raw_records", 9)
}

func TestAnAPINotEnabledForTheServerSaysSo(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	browser := client.ActingAs(&user)
	seedGoogle(google, client.Now())
	google.Enabled = false

	back := linkGoogle(t, browser, "")
	if back != "/account/connections?provider=google_health&result=not_enabled" {
		t.Fatalf("sent back to %q", back)
	}
	browser.Get(back).AssertOK().AssertProp("result", map[string]any{"provider": "Google Health", "result": "not_enabled"})
	check := func() {
		t.Helper()
		conn := connectionOf(t, client, user.ID)
		if conn.Status != models.ConnectionNotLinked || conn.LastError == nil || !strings.Contains(*conn.LastError, "isn't enabled") {
			t.Fatalf("connection = %+v", conn)
		}
	}
	check()
	browser.Post("/account/connections/google_health/sync", nil)
	check()

	google.Mu.Lock()
	google.Enabled = true
	google.Mu.Unlock()
	browser.Post("/account/connections/google_health/sync", nil)
	client.AssertDatabaseHas("connections", db.Values{"user_id": user.ID, "status": "connected", "last_error": nil})
	client.AssertDatabaseCount("raw_records", 9)
}

func TestEveryDataTypeSyncsWithItsHistory(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	now := client.Now()
	google.Mu.Lock()
	for dataType := range mockgooglehealth.DataTypes {
		google.Points[dataType] = []map[string]any{
			mockgooglehealth.Point(dataType, now.Add(-30*time.Hour)),
			mockgooglehealth.Point(dataType, now.AddDate(-2, 0, 0)),
		}
	}
	google.Mu.Unlock()

	linkGoogle(t, client.ActingAs(&user), "")
	if conn := connectionOf(t, client, user.ID); conn.LastError != nil {
		t.Fatalf("last error = %s", *conn.LastError)
	}
	for dataType := range mockgooglehealth.DataTypes {
		if got := googleRecords(t, client, strings.ReplaceAll(dataType, "-", "_")); got != 2 {
			t.Errorf("%s: %d records, want 2", dataType, got)
		}
	}
}

func TestALinkedAccountGetsTheHistoryOfATypeItHasNotRead(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	now := client.Now()
	seedGoogle(google, now)
	linkGoogle(t, client.ActingAs(&user), "")
	conn := connectionOf(t, client, user.ID)
	// As linked when the sync didn't list these types.
	if _, err := db.Exec(client.Context(), "update connections set cursors = cursors - array['activity-level', 'speed', 'step-cadence']"); err != nil {
		t.Fatal(err)
	}
	google.Mu.Lock()
	for _, dataType := range []string{"activity-level", "speed", "step-cadence"} {
		google.Points[dataType] = []map[string]any{
			mockgooglehealth.Point(dataType, now.Add(-time.Hour)), mockgooglehealth.Point(dataType, now.AddDate(-3, 0, 0)),
		}
	}
	google.Refuse["step-cadence"] = http.StatusNotFound
	clear(google.Requests)
	google.Mu.Unlock()

	client.Attempt(jobs.SyncConnection{ConnectionID: conn.ID}).AssertSucceeded()
	for kind, want := range map[string]int{"activity_level": 2, "speed": 2, "step_cadence": 0, "steps": 2} {
		if got := googleRecords(t, client, kind); got != want {
			t.Errorf("%s: %d records, want %d", kind, got, want)
		}
	}
	google.Mu.Lock()
	if got := google.Requests["/v4/users/me/dataTypes/steps/dataPoints"]; got != 1 {
		t.Errorf("%d steps requests, want the latest days' only", got)
	}
	clear(google.Refuse)
	google.Mu.Unlock()
	if conn := connectionOf(t, client, user.ID); conn.LastError == nil || !strings.HasPrefix(*conn.LastError, "Step cadence couldn't sync.") {
		t.Errorf("last error = %v", conn.LastError)
	}

	client.Attempt(jobs.SyncConnection{ConnectionID: conn.ID}).AssertSucceeded()
	if got := googleRecords(t, client, "step_cadence"); got != 2 {
		t.Errorf("%d step cadences once served, want 2", got)
	}
}

func TestSensorsReadAtOneTimeAreRecordsOfTheirOwn(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	at := client.Now().Add(-time.Hour)
	for sensor, celsius := range map[string]float64{"SKIN_TEMPERATURE_SENSOR": 30, "INTERNAL_DEVICE_TEMPERATURE_SENSOR": 20} {
		point := mockgooglehealth.Point("skin-temperature-sensors", at)
		body := point["skinTemperatureSensors"].(map[string]any)
		body["temperatureCelsius"], body["metadata"] = celsius, map[string]any{"sensorType": sensor}
		google.Points["skin-temperature-sensors"] = append(google.Points["skin-temperature-sensors"], point)
	}

	linkGoogle(t, client.ActingAs(&user), "")
	client.Attempt(jobs.SyncConnection{ConnectionID: connectionOf(t, client, user.ID).ID}).AssertSucceeded()
	if got := googleRecords(t, client, "skin_temperature_sensors"); got != 2 {
		t.Errorf("%d readings, want each sensor's", got)
	}
	client.AssertDatabaseCount("raw_records", 2)
}

func TestPointsTheAPICutsOffAPageAreRead(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	google.PageCap = 40
	now := client.Now().UTC().Truncate(time.Minute)
	const each = 150
	for _, start := range []time.Time{now, now.AddDate(0, 0, -20)} {
		for i := range each {
			// Two at a time, from two platforms.
			at := start.Add(-time.Duration(i+1) * time.Minute)
			other := mockgooglehealth.Steps(at, 7)
			other["dataSource"] = map[string]any{"platform": "HEALTH_CONNECT"}
			google.Points["steps"] = append(google.Points["steps"], mockgooglehealth.Steps(at, 5), other)
			google.Points["heart-rate"] = append(google.Points["heart-rate"], mockgooglehealth.HeartRate(at, 60))
		}
	}

	linkGoogle(t, client.ActingAs(&user), "")
	if got := googleRecords(t, client, "steps"); got != 4*each {
		t.Errorf("%d steps, want %d", got, 4*each)
	}
	if got := googleRecords(t, client, "heart_rate"); got != 2*each {
		t.Errorf("%d heart rates, want %d", got, 2*each)
	}
	conn := connectionOf(t, client, user.ID)
	client.Attempt(jobs.SyncConnection{ConnectionID: conn.ID}).AssertSucceeded()
	if got := googleRecords(t, client, "steps"); got != 4*each {
		t.Errorf("%d steps after another sync, want %d", got, 4*each)
	}
}

func TestZonesGoogleWorksOutForAnyDayStopAtTheEarliestRecord(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	seedGoogle(google, client.Now())
	google.EveryDaysZones = true
	google.Now = client.Now

	linkGoogle(t, client.ActingAs(&user), "")
	// The earliest record is the steps of two years ago.
	today, first := client.Now().UTC().Truncate(24*time.Hour), client.Now().AddDate(-2, 0, 0).UTC().Truncate(24*time.Hour)
	want := int(today.Sub(first)/(24*time.Hour)) + 1
	if got := googleRecords(t, client, "daily_heart_rate_zones"); got != want {
		t.Errorf("%d days of zones, want %d", got, want)
	}
	conn := connectionOf(t, client, user.ID)
	for name, cursor := range conn.Cursors.V {
		if !strings.Contains(string(cursor), `"done":true`) && !strings.Contains(string(cursor), `"done": true`) {
			t.Errorf("%s: cursor = %s, want done", name, cursor)
		}
	}

	// One already read past the earliest record is done at once.
	if _, err := db.Exec(client.Context(), `update connections set cursors = cursors || '{"daily-heart-rate-zones": {"before": "1878-01-30T00:00:00Z", "done": false}}'`); err != nil {
		t.Fatal(err)
	}
	path := "/v4/users/me/dataTypes/daily-heart-rate-zones/dataPoints"
	google.Mu.Lock()
	google.Requests[path] = 0
	google.Mu.Unlock()
	client.Attempt(jobs.SyncConnection{ConnectionID: conn.ID}).AssertSucceeded()
	if cursor := string(connectionOf(t, client, user.ID).Cursors.V["daily-heart-rate-zones"]); !strings.Contains(cursor, "true") {
		t.Errorf("cursor = %s, want done", cursor)
	}
	google.Mu.Lock()
	defer google.Mu.Unlock()
	if google.Requests[path] != 1 {
		t.Errorf("%d requests, want the latest days' only", google.Requests[path])
	}
}

func TestALongHistoryHoldsUpNoOther(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	seedGoogle(google, client.Now())
	for d := range 200 {
		google.Points["heart-rate"] = append(google.Points["heart-rate"], mockgooglehealth.HeartRate(client.Now().AddDate(0, 0, -d-1), 60))
	}
	google.Linked = false
	linkGoogle(t, client.ActingAs(&user), "")
	google.Linked = true
	// The run's time is up a few windows into the heart rate's history.
	google.Before = func(requested string) {
		if strings.HasSuffix(requested, "/heart-rate/dataPoints") && google.Requests[requested] == 8 {
			client.Travel(11 * time.Minute)
		}
	}

	conn := connectionOf(t, client, user.ID)
	more, err := connections.Sync(client.Context(), providers.Find("google_health"), conn.ID)
	if err != nil || !more {
		t.Fatalf("more = %v, %v; want more", more, err)
	}
	if got := googleRecords(t, client, "sleep"); got != 2 {
		t.Errorf("%d nights, want both", got)
	}
}

func TestARefusedDataTypeHoldsUpNoOther(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	seedGoogle(google, client.Now())
	google.Refuse["steps"] = http.StatusForbidden
	google.Refuse["heart-rate"] = http.StatusBadRequest
	google.Refuse["daily-vo2-max"] = http.StatusBadRequest
	// The first run's time is up before it reads any history.
	path := "/v4/users/me/dataTypes/sleep/dataPoints"
	google.Before = func(requested string) {
		if requested == path && google.Requests[path] == 1 {
			client.Travel(11 * time.Minute)
		}
	}

	linkGoogle(t, client.ActingAs(&user), "")
	conn := connectionOf(t, client, user.ID)
	want := "Steps, daily VO2 max and heart rate couldn't sync. They'll be tried again at the next sync."
	if conn.Status != models.ConnectionConnected || conn.LastSyncAt == nil || conn.LastError == nil || *conn.LastError != want {
		t.Fatalf("connection = %+v, last error %v", conn, conn.LastError)
	}
	for kind, want := range map[string]int{"heart_rate": 0, "steps": 0, "daily_resting_heart_rate": 2, "sleep": 2} {
		if got := googleRecords(t, client, kind); got != want {
			t.Errorf("%s: %d records, want %d", kind, got, want)
		}
	}
	// One request a run: the run that ran out of time and the one after.
	google.Mu.Lock()
	if got := google.Requests["/v4/users/me/dataTypes/steps/dataPoints"]; got != 2 {
		t.Errorf("%d requests for the refused type, want 2", got)
	}
	clear(google.Refuse)
	google.Before = nil
	google.Mu.Unlock()

	// Once it's served, its whole history follows.
	client.Attempt(jobs.SyncConnection{ConnectionID: conn.ID}).AssertSucceeded()
	client.AssertDatabaseHas("connections", db.Values{"user_id": user.ID, "last_error": nil})
	client.AssertDatabaseCount("raw_records", 9)
}

func TestWhatTheProviderAnswersNeverReachesThePerson(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	browser := client.ActingAs(&user)
	seedGoogle(google, client.Now())
	linkGoogle(t, browser, "")

	for refused, want := range map[int]string{
		1:                               "Active calories couldn't sync. They'll be tried again at the next sync.",
		2:                               "Active calories and altitude couldn't sync. They'll be tried again at the next sync.",
		5:                               "Active calories, altitude and 3 more couldn't sync. They'll be tried again at the next sync.",
		len(mockgooglehealth.DataTypes): "Google Health couldn't sync. It'll be tried again within 3 hours, or use Sync Now.",
	} {
		names := []string{"active-energy-burned", "altitude", "exercise", "heart-rate", "sleep"}
		if refused > len(names) {
			names = slices.Collect(maps.Keys(mockgooglehealth.DataTypes))
		}
		google.Mu.Lock()
		clear(google.Refuse)
		for _, name := range names[:refused] {
			google.Refuse[name] = http.StatusBadRequest
		}
		google.Mu.Unlock()
		client.Attempt(jobs.SyncConnection{ConnectionID: connectionOf(t, client, user.ID).ID}).AssertSucceeded()

		page := browser.Get("/account/connections").AssertOK()
		page.AssertProp("connections.0.last_error", want)
		for _, raw := range []string{"/v4/", "Refused", "active-energy-burned", "heart_rate"} {
			page.AssertDontSee(raw)
		}
		// The status is looked for in the connection alone, without its sync
		// time: the time's fraction and the person's ID can hold a 400 too.
		conn := page.Prop[map[string]any]("connections.0")
		delete(conn, "last_sync_at")
		if shown := fmt.Sprint(conn); strings.Contains(shown, "400") {
			t.Errorf("connection = %s, want no 400", shown)
		}
	}
}

func TestASyncToldToStopLeavesTheRestToTheNext(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	seedGoogle(google, client.Now())
	google.Linked = false
	linkGoogle(t, client.ActingAs(&user), "")
	google.Linked = true
	conn := connectionOf(t, client, user.ID)
	stop := make(chan struct{})
	google.Before = func(requested string) {
		// The first history request, after every type's latest days.
		if strings.HasSuffix(requested, "/steps/dataPoints") && google.Requests[requested] == 2 {
			close(stop)
		}
	}

	more, err := connections.Sync(stopping.With(client.Context(), stop), providers.Find("google_health"), conn.ID)
	if err != nil || !more {
		t.Fatalf("more = %v, %v; want more", more, err)
	}
	conn = connectionOf(t, client, user.ID)
	if conn.SyncStartedAt != nil || conn.LastError != nil {
		t.Fatalf("connection = %+v, want it free for the next run", conn)
	}
	google.Mu.Lock()
	google.Before = nil
	google.Mu.Unlock()
	client.Attempt(jobs.SyncConnection{ConnectionID: conn.ID}).AssertSucceeded()
	client.AssertDatabaseCount("raw_records", 9)
}

func TestASyncWhoseWorkerWasKilledIsTakenOver(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	seedGoogle(google, client.Now())
	linkGoogle(t, client.ActingAs(&user), "")
	conn := connectionOf(t, client, user.ID)
	claimed := func(ago time.Duration) {
		t.Helper()
		if err := model.Update(client.Context(), &conn, db.Values{"sync_started_at": client.Now().Add(-ago), "last_sync_at": nil}); err != nil {
			t.Fatal(err)
		}
		client.Attempt(jobs.SyncConnection{ConnectionID: conn.ID}).AssertSucceeded()
	}

	claimed(40 * time.Second)
	if conn := connectionOf(t, client, user.ID); conn.LastSyncAt != nil {
		t.Error("a connection another run holds was synced")
	}
	claimed(46 * time.Second)
	if conn := connectionOf(t, client, user.ID); conn.LastSyncAt == nil || conn.SyncStartedAt != nil {
		t.Errorf("connection = %+v, want it synced", conn)
	}
}

func TestAnExpiredAccessTokenIsRefreshed(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	seedGoogle(google, client.Now())
	linkGoogle(t, client.ActingAs(&user), "")
	before := connectionOf(t, client, user.ID)

	client.Travel(2 * time.Hour)
	google.Mu.Lock()
	google.Now = client.Now
	google.Mu.Unlock()
	client.Attempt(jobs.SyncConnection{ConnectionID: before.ID}).AssertSucceeded()

	after := connectionOf(t, client, user.ID)
	if after.AccessToken.Value == before.AccessToken.Value || !after.TokenExpiresAt.After(*before.TokenExpiresAt) ||
		after.RefreshToken.Value != before.RefreshToken.Value || after.LastError != nil {
		t.Fatalf("connection after = %+v", after)
	}
}

func TestARefusedRefreshTokenAsksToConnectAgain(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	seedGoogle(google, client.Now())
	linkGoogle(t, client.ActingAs(&user), "")
	google.RevokeAll()

	client.Attempt(jobs.SyncConnection{ConnectionID: connectionOf(t, client, user.ID).ID}).AssertSucceeded()
	conn := connectionOf(t, client, user.ID)
	if conn.Status != models.ConnectionRelink || conn.LastError == nil {
		t.Fatalf("connection = %+v", conn)
	}
	client.ActingAs(&user).Post("/account/connections/google_health/sync", nil).AssertConflict()

	// Connecting again picks up where it was.
	linkGoogle(t, client.ActingAs(&user), "")
	client.AssertDatabaseHas("connections", db.Values{"user_id": user.ID, "status": "connected", "last_error": nil})
}

func TestTheSyncBacksOffWhenThrottled(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	seedGoogle(google, client.Now())
	google.Throttle = 3

	linkGoogle(t, client.ActingAs(&user), "")
	client.AssertDatabaseHas("connections", db.Values{"user_id": user.ID, "status": "connected", "last_error": nil})
	client.AssertDatabaseCount("raw_records", 9)
}

func TestDisconnectingRevokesAtGoogleAndKeepsTheRecords(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	user := client.Create(factories.User)
	browser := client.ActingAs(&user)
	seedGoogle(google, client.Now())
	linkGoogle(t, browser, "")
	refresh := connectionOf(t, client, user.ID).RefreshToken.Value

	other := client.Create(factories.User)
	client.ActingAs(&other).Delete("/account/connections/google_health").AssertNotFound()

	browser.Delete("/account/connections/google_health")
	client.AssertDatabaseEmpty("connections")
	client.AssertDatabaseCount("raw_records", 9)
	google.Mu.Lock()
	defer google.Mu.Unlock()
	if !slices.Contains(google.Revoked, refresh) {
		t.Fatalf("revoked %v, not the refresh token", google.Revoked)
	}
}

func TestTheAppReadsConnectionsAndAsksForASync(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	seedGoogle(google, client.Now())
	write, userID := writeToken(t, client)
	read := readToken(t, client, userID)
	user := client.Find[models.User](userID)

	res := client.NewBrowser().WithToken(read).Get("/api/connections").AssertOK()
	res.AssertJSONPath("connections.0.provider", "google_health").
		AssertJSONPath("connections.0.connected", false).
		AssertJSONPath("connections.0.link_url", "http://localhost:8000/connections/google_health/link?return_to=dev.dvjn.vitals%3A%2Fconnections")
	client.NewBrowser().WithToken(write).Post("/api/connections/google_health/sync", nil).AssertNotFound()

	linkGoogle(t, client.ActingAs(&user), "dev.dvjn.vitals:/connections")
	client.NewBrowser().WithToken(read).Get("/api/connections").AssertOK().
		AssertJSONPath("connections.0.status", "connected").
		AssertJSONPath("connections.0.last_error", nil)

	client.NewBrowser().WithToken(read).Post("/api/connections/google_health/sync", nil).AssertForbidden()
	queued := queuetest.New(client)
	client.NewBrowser().WithToken(write).Post("/api/connections/google_health/sync", nil).AssertStatus(http.StatusAccepted)
	queued.AssertPushedTimes[jobs.SyncConnection](1)
}

func TestTheSchedulerQueuesConnectionsDueASync(t *testing.T) {
	google, client := startMockGoogleHealth(t)
	seedGoogle(google, client.Now())
	due := client.Create(factories.User)
	fresh := client.Create(factories.User)
	refused := client.Create(factories.User)
	for _, u := range []models.User{due, fresh, refused} {
		linkGoogle(t, client.ActingAs(&u), "")
	}
	ctx := client.Context()
	if _, err := db.Exec(ctx, "update connections set last_sync_at = ? where user_id in (?, ?)", client.Now().Add(-4*time.Hour), due.ID, refused.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "update connections set status = 'relink' where user_id = ?", refused.ID); err != nil {
		t.Fatal(err)
	}

	queued := queuetest.New(client)
	if err := jobs.QueueConnectionSyncs(ctx); err != nil {
		t.Fatal(err)
	}
	dueConn := connectionOf(t, client, due.ID)
	queued.AssertPushedTimes[jobs.SyncConnection](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncConnection]) bool { return job.Job.ConnectionID == dueConn.ID })
}
