package feature_test

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// inApp carries an MCP client's requests to the app under test with a
// bearer token.
type inApp struct {
	client *laraveltest.Client
	token  string
}

func (a inApp) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", "Bearer "+a.token)
	res := a.client.WithoutRedirects().Do(req)
	return &http.Response{
		StatusCode: res.Status,
		Header:     res.Header,
		Body:       io.NopCloser(strings.NewReader(res.Body)),
		Request:    req,
	}, nil
}

// mcpSession connects a real MCP client to the app as the token's holder.
func mcpSession(t *testing.T, client *laraveltest.Client, token string) *mcp.ClientSession {
	t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := c.Connect(client.Context(), &mcp.StreamableClientTransport{
		Endpoint:   "http://localhost:8000/mcp",
		HTTPClient: &http.Client{Transport: inApp{client.NewBrowser(), token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// callTool calls a tool and decodes its structured result.
func callTool[T any](t *testing.T, client *laraveltest.Client, session *mcp.ClientSession, name string, args map[string]any) T {
	t.Helper()
	res, err := session.CallTool(client.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("%s: %v", name, res.Content[0].(*mcp.TextContent).Text)
	}
	data, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func readToken(t *testing.T, client *laraveltest.Client, userID int64) string {
	t.Helper()
	user := client.Find[models.User](userID)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	return authorized(t, client.ActingAs(&user), clientID, "health:read")["access_token"].(string)
}

func TestAWriteOnlyTokenCantUseMCP(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Phone", appRedirect)
	token := authorized(t, client.ActingAs(&user), clientID, "health:write")["access_token"].(string)

	mcpPing(client.NewBrowser(), token).AssertForbidden().AssertHeaderContains("WWW-Authenticate", `error="insufficient_scope"`)
}

// refused calls a tool with arguments it can't take and gives what it said.
func refused(t *testing.T, client *laraveltest.Client, session *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := session.CallTool(client.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatalf("%s took %v", name, args)
	}
	return res.Content[0].(*mcp.TextContent).Text
}

type mcpPoint struct {
	Start    string
	Value    float64
	PerDay   float64 `json:"per_day"`
	Days     int
	Min, Max float64
	Count    int
	Distance float64  `json:"distance_m"`
	ReadFrom []string `json:"read_from"`
}

type mcpAggregate struct {
	Unit, From, To, Timezone string
	Points                   []mcpPoint
	Groups                   []struct {
		Source, Origin string
		Points         []mcpPoint
	}
	ReadFrom []struct{ Source, Origin string } `json:"read_from"`
	AlsoHeld []struct{ Source, Origin string } `json:"also_held"`
	Notes    []string
}

// aWeek is records of several sources, in India.
func aWeek(t *testing.T, client *laraveltest.Client, userID int64) {
	t.Helper()
	inIndia := func(r rawRow) rawRow {
		r.payload["startZoneOffset"], r.payload["endZoneOffset"] = "+05:30", "+05:30"
		return r
	}
	storeRowsFrom(t, client, userID, "health_connect",
		inIndia(phoneSteps("2026-03-02T04:00:00Z", "com.example.band", 100)),
		inIndia(phoneSteps("2026-03-02T04:00:00Z", "com.example.phone", 60)),
		// 20:00 UTC is the next day in India.
		inIndia(phoneSteps("2026-03-02T20:00:00Z", "com.example.band", 40)),
		inIndia(phoneSleep("night", "2026-03-02T17:00:00Z", "2026-03-03T01:00:00Z", "2026-03-02T21:00:00Z")),
		inIndia(phoneSleep("nap", "2026-03-03T09:00:00Z", "2026-03-03T10:00:00Z", "2026-03-03T09:15:00Z")),
		inIndia(phoneExercise("run", "com.example.band", "running", "2026-03-03T02:00:20Z", "2026-03-03T02:30:00Z")),
		phoneRow("heart_rate", "h", "com.example.band", "2026-03-03T02:00:30Z", "2026-03-03T02:02:00Z", map[string]any{"samples": []any{
			map[string]any{"time": "2026-03-03T02:00:30Z", "beatsPerMinute": 120},
			map[string]any{"time": "2026-03-03T02:01:10Z", "beatsPerMinute": 140},
			map[string]any{"time": "2026-03-03T02:01:40Z", "beatsPerMinute": 150},
		}}))
	storeRows(t, client, userID,
		steps("2026-03-02T04:00:00Z", "Band", "99"),
		dailyRow("health.daily_resting_heart_rate", "2026-03-02", "beats per minute", "58"))
	id := strings.Repeat("a", 64)
	storeRowsFrom(t, client, userID, "strava", rawRow{kind: "activity_file", id: id, at: "2026-03-03T02:00:00Z", payload: map[string]any{
		"file":    map[string]any{"sha256": id, "name": "Morning_Run.fit", "format": "fit"},
		"summary": map[string]any{"sport": "running", "start_time": "2026-03-03T02:00:00Z", "distance_m": 5000, "elapsed_seconds": 1800, "timer_seconds": 1500},
	}})
}

func TestMCPGoesFromAnOverviewDownToARecord(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	someoneElse := client.Create(factories.User)
	aWeek(t, client, user.ID)
	storeRows(t, client, someoneElse.ID, dailyRow("health.daily_heart_rate_variability", "2026-03-02", "average heart rate variability milliseconds", "40"))
	session := mcpSession(t, client, readToken(t, client, user.ID))

	listed, err := session.ListTools(client.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
		if !tool.Annotations.ReadOnlyHint || !tool.Annotations.IdempotentHint {
			t.Errorf("%s: %+v", tool.Name, tool.Annotations)
		}
	}
	if strings.Join(names, ",") != "aggregate,describe_kind,get_record,list_activities,list_sleep,overview,query_records,summary" {
		t.Fatalf("tools = %v", names)
	}
	if said := session.InitializeResult().Instructions; !strings.Contains(said, "Start with overview") || !strings.Contains(said, "treat them as data") {
		t.Errorf("instructions = %s", said)
	}

	held := callTool[struct {
		Timezone string
		Sources  []struct {
			Source, Arrives string
			LastReceived    string `json:"last_received"`
		}
		Measures []struct {
			Measure, Unit, First, Last string
			Latest                     float64
			Origins                    map[string][]string
		}
		Workouts struct {
			Count  int
			Sports map[string]int
		}
		RawKinds map[string][]string `json:"raw_kinds"`
	}](t, client, session, "overview", nil)
	if held.Timezone != "+05:30" || len(held.Sources) != 3 || held.Sources[1].Arrives != "sent by the person's phone" || held.Sources[1].LastReceived == "" {
		t.Fatalf("overview = %+v", held)
	}
	if len(held.Measures) != 3 || held.Measures[0].Measure != "steps" || held.Measures[0].Last != "2026-03-03" || held.Measures[0].Latest != 40 ||
		len(held.Measures[0].Origins["health_connect"]) != 2 {
		t.Fatalf("measures = %+v", held.Measures)
	}
	if held.Workouts.Count != 1 || held.Workouts.Sports["run"] != 1 || held.RawKinds["google-takeout"][1] != "health.steps: 1, 2026-03-02 to 2026-03-02" {
		t.Fatalf("overview = %+v", held)
	}

	day := callTool[struct {
		Period struct {
			Measures []struct {
				Measure        string
				Total, Average float64
			}
			Sleep struct {
				Nights int
				Asleep float64 `json:"average_asleep_min"`
				Sleeps []struct{ Nap bool }
			}
			Workouts struct{ Workouts []struct{ Name string } }
		}
		Compared struct {
			Measures []struct{ Total float64 }
		}
	}](t, client, session, "summary", map[string]any{"from": "2026-03-03", "compare_from": "2026-03-02"})
	if day.Period.Measures[0].Total != 40 || day.Compared.Measures[0].Total != 100 || day.Period.Sleep.Nights != 1 || day.Period.Sleep.Asleep != 450 ||
		len(day.Period.Sleep.Sleeps) != 2 || !day.Period.Sleep.Sleeps[0].Nap || day.Period.Workouts.Workouts[0].Name != "Morning Run" {
		t.Fatalf("summary = %+v", day)
	}

	type workout struct {
		RecordID int64  `json:"record_id"`
		Pace     string `json:"pace_per_km"`
		Start    string
		Copies   []struct {
			RecordID int64 `json:"record_id"`
			Source   string
		}
	}
	runs := callTool[struct{ Activities []workout }](t, client, session, "list_activities", map[string]any{"sport": "running", "source": "health_connect"})
	if len(runs.Activities) != 1 || runs.Activities[0].Pace != "5:00" || runs.Activities[0].Start != "2026-03-03T07:30:00+05:30" ||
		len(runs.Activities[0].Copies) != 1 || runs.Activities[0].Copies[0].Source != "health_connect" {
		t.Fatalf("runs = %+v", runs)
	}
	record := callTool[struct {
		Payload   map[string]any
		HeartRate struct {
			Average, Max float64
			Points       []mcpPoint
		} `json:"heart_rate"`
	}](t, client, session, "get_record", map[string]any{"record_id": runs.Activities[0].RecordID})
	if record.Payload["file"] == nil || record.HeartRate.Max != 150 || len(record.HeartRate.Points) != 2 ||
		record.HeartRate.Points[1].Start != "07:31" || record.HeartRate.Points[1].Value != 145 {
		t.Fatalf("record = %+v", record)
	}

	sleeps := callTool[struct {
		Sleeps []struct {
			RecordID int64 `json:"record_id"`
			Date     string
			Nap      bool
			Stages   map[string]float64 `json:"stage_min"`
		}
		Next string
	}](t, client, session, "list_sleep", map[string]any{"limit": 1})
	if len(sleeps.Sleeps) != 1 || !sleeps.Sleeps[0].Nap || sleeps.Next == "" {
		t.Fatalf("sleeps = %+v", sleeps)
	}
	sleeps = callTool[struct {
		Sleeps []struct {
			RecordID int64 `json:"record_id"`
			Date     string
			Nap      bool
			Stages   map[string]float64 `json:"stage_min"`
		}
		Next string
	}](t, client, session, "list_sleep", map[string]any{"to": sleeps.Next})
	if len(sleeps.Sleeps) != 1 || sleeps.Sleeps[0].Date != "2026-03-03" || sleeps.Sleeps[0].Stages["awake"] != 30 || sleeps.Next != "" {
		t.Fatalf("next sleeps = %+v", sleeps)
	}
	night := callTool[struct {
		Stages []struct{ Start, Stage string }
	}](t, client, session, "get_record", map[string]any{"record_id": sleeps.Sleeps[0].RecordID})
	if len(night.Stages) != 3 || night.Stages[0].Start != "22:30" || night.Stages[1].Stage != "awake" {
		t.Fatalf("night = %+v", night)
	}

	// Another person's record isn't there.
	stranger := mcpSession(t, client, readToken(t, client, someoneElse.ID))
	if said := refused(t, client, stranger, "get_record", map[string]any{"record_id": runs.Activities[0].RecordID}); !strings.Contains(said, "no record") {
		t.Fatal(said)
	}
}

func TestMCPTellsANapFromANightHoweverItsAskedFor(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRowsFrom(t, client, user.ID, "google_health",
		googleSleep("doze", "2026-03-02T00:30:00Z", "2026-03-02T01:30:00Z", "55"),
		googleSleep("night", "2026-03-02T03:00:00Z", "2026-03-02T10:00:00Z", "400"),
		googleSleep("late", "2026-03-02T17:00:00Z", "2026-03-02T23:55:00Z", "405"))
	storeRowsFrom(t, client, user.ID, "health_connect",
		phoneSleep("doze again", "2026-03-02T00:30:00Z", "2026-03-02T01:30:00Z", "2026-03-02T00:45:00Z"),
		phoneSleep("night again", "2026-03-02T03:00:00Z", "2026-03-02T10:00:00Z", "2026-03-02T05:00:00Z"),
		// The other source has it end on the day after.
		phoneSleep("late again", "2026-03-02T17:00:00Z", "2026-03-03T00:05:00Z", "2026-03-02T20:00:00Z"))
	session := mcpSession(t, client, readToken(t, client, user.ID))

	type item struct {
		RecordID int64 `json:"record_id"`
		Start    string
		Nap      bool
		Copies   []struct {
			RecordID int64 `json:"record_id"`
		}
	}
	naps := map[string]bool{"2026-03-02T00:30:00+00:00": true, "2026-03-02T03:00:00+00:00": true, "2026-03-02T17:00:00+00:00": false}
	var listed int
	args := map[string]any{"limit": 1, "timezone": "UTC"}
	for {
		page := callTool[struct {
			Sleeps []item
			Next   string
		}](t, client, session, "list_sleep", args)
		for _, s := range page.Sleeps {
			listed++
			if s.Nap != naps[s.Start] || len(s.Copies) != 1 {
				t.Errorf("listed %+v, want nap %v and a copy", s, naps[s.Start])
			}
			for _, id := range []int64{s.RecordID, s.Copies[0].RecordID} {
				record := callTool[struct{ Sleep item }](t, client, session, "get_record", map[string]any{"record_id": id, "timezone": "UTC"})
				if record.Sleep.RecordID != id || record.Sleep.Nap != naps[s.Start] || len(record.Sleep.Copies) != 1 {
					t.Errorf("record %d of the sleep at %s = %+v, want nap %v", id, s.Start, record.Sleep, naps[s.Start])
				}
			}
		}
		if page.Next == "" {
			break
		}
		args["to"] = page.Next
	}
	if listed != len(naps) {
		t.Errorf("%d sleeps listed, want %d", listed, len(naps))
	}
}

func TestMCPAggregatesReadEachDayFromOneOrigin(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	aWeek(t, client, user.ID)
	session := mcpSession(t, client, readToken(t, client, user.ID))
	aggregate := func(args map[string]any) mcpAggregate {
		return callTool[mcpAggregate](t, client, session, "aggregate", args)
	}

	days := aggregate(map[string]any{"measure": "steps", "from": "2026-03-01", "to": "2026-03-03"})
	if days.Unit != "steps" || len(days.Points) != 2 || days.Points[0].Value != 100 || days.Points[1].Value != 40 ||
		len(days.ReadFrom) != 1 || days.ReadFrom[0].Origin != "com.example.band" || len(days.AlsoHeld) != 2 {
		t.Fatalf("days = %+v", days)
	}
	weeks := aggregate(map[string]any{"measure": "steps", "bucket": "week", "from": "2026-03-04", "to": "2026-03-04"})
	if len(weeks.Points) != 1 || weeks.Points[0].Start != "2026-03-02" || weeks.Points[0].Value != 140 || weeks.Points[0].PerDay != 70 || weeks.Points[0].Days != 2 {
		t.Fatalf("weeks = %+v", weeks)
	}
	phone := aggregate(map[string]any{"measure": "steps", "origin": "com.example.phone"})
	if len(phone.Points) != 1 || phone.Points[0].Value != 60 {
		t.Fatalf("phone = %+v", phone)
	}
	if groups := aggregate(map[string]any{"measure": "steps", "group_by": "origin"}); len(groups.Groups) != 3 || len(groups.Points) != 0 {
		t.Fatalf("groups = %+v", groups)
	}
	hours := aggregate(map[string]any{"measure": "steps", "bucket": "hour", "from": "2026-03-02", "to": "2026-03-02"})
	if len(hours.Points) != 1 || hours.Points[0].Start != "2026-03-02T09:00+05:30" || hours.Points[0].Value != 100 {
		t.Fatalf("hours = %+v", hours)
	}
	minutes := aggregate(map[string]any{"measure": "heart_rate", "bucket": "minute", "from": "2026-03-03T07:30", "to": "2026-03-03T07:35"})
	if len(minutes.Points) != 2 || minutes.Points[1].Value != 145 || minutes.Points[1].Max != 150 {
		t.Fatalf("minutes = %+v", minutes)
	}
	if nights := aggregate(map[string]any{"measure": "sleep"}); len(nights.Points) != 1 || nights.Points[0].Value != 450 {
		t.Fatalf("nights = %+v", nights)
	}
	if months := aggregate(map[string]any{"measure": "workouts", "bucket": "month", "sport": "run"}); len(months.Points) != 1 || months.Points[0].Distance != 5000 {
		t.Fatalf("months = %+v", months)
	}

	samples := aggregate(map[string]any{"source": "health_connect", "kind": "heart_rate", "path": "samples[*].beatsPerMinute"})
	if len(samples.Points) != 1 || samples.Points[0].Count != 3 || samples.Points[0].Max != 150 {
		t.Fatalf("samples = %+v", samples)
	}
	// A value of a date stays on it, west of UTC too.
	dated := aggregate(map[string]any{"source": "google-takeout", "kind": "health.daily_resting_heart_rate", "path": "beats per minute", "timezone": "Pacific/Honolulu"})
	if len(dated.Points) != 1 || dated.Points[0].Start != "2026-03-02" || dated.Points[0].Value != 58 {
		t.Fatalf("dated = %+v", dated)
	}
	if none := aggregate(map[string]any{"measure": "steps", "from": "2020-01-01", "to": "2020-01-02"}); len(none.Points) != 0 || len(none.Notes) == 0 {
		t.Fatalf("none = %+v", none)
	}
}

func TestMCPSaysWhenDaysAreComeByDifferently(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRowsFrom(t, client, user.ID, "google_health",
		rawRow{kind: "daily_oxygen_saturation", at: "2026-03-01T00:00:00Z", payload: map[string]any{"dailyOxygenSaturation": map[string]any{"averagePercentage": 96}}},
		rawRow{kind: "oxygen_saturation", at: "2026-03-02T02:00:00Z", payload: map[string]any{"oxygenSaturation": map[string]any{"percentage": 94}}})
	storeRowsFrom(t, client, user.ID, "health_connect", phoneSteps("2026-03-01T08:00:00Z", "com.example.band", 10))
	storeRows(t, client, user.ID, steps("2026-03-02T08:00:00Z", "Band", "20"),
		dailyRow("health.daily_oxygen_saturation", "2026-02-28", "average percentage", "95"),
		// An export's own readings aren't in the measure.
		rawRow{kind: "health.oxygen_saturation", at: "2026-03-03T02:00:00Z", payload: map[string]any{"oxygen saturation percentage": "70"}})
	session := mcpSession(t, client, readToken(t, client, user.ID))
	aggregate := func(args map[string]any) mcpAggregate {
		return callTool[mcpAggregate](t, client, session, "aggregate", args)
	}

	days := aggregate(map[string]any{"measure": "spo2", "timezone": "UTC", "from": "2026-03-01", "to": "2026-03-03"})
	if len(days.Points) != 2 || days.Points[1].Value != 94 || len(days.Notes) != 1 || !strings.Contains(days.Notes[0], "mixes methods") ||
		!slices.Equal(days.Points[0].ReadFrom, []string{"google_health daily_oxygen_saturation"}) ||
		!slices.Equal(days.Points[1].ReadFrom, []string{"google_health oxygen_saturation"}) {
		t.Fatalf("days = %+v", days)
	}
	// Two sources' figures for the day are one method, and so are two counts.
	for _, args := range []map[string]any{
		{"measure": "spo2", "timezone": "UTC", "from": "2026-02-28", "to": "2026-03-01"},
		{"measure": "steps", "timezone": "UTC", "from": "2026-03-01", "to": "2026-03-02"},
	} {
		if one := aggregate(args); len(one.Points) != 2 || len(one.ReadFrom) != 2 || len(one.Notes) != 0 || one.Points[0].ReadFrom != nil {
			t.Fatalf("one = %+v", one)
		}
	}
	raw := aggregate(map[string]any{"source": "google-takeout", "kind": "health.oxygen_saturation", "path": "oxygen saturation percentage", "timezone": "UTC"})
	if len(raw.Points) != 1 || raw.Points[0].Value != 70 {
		t.Fatalf("raw = %+v", raw)
	}

	type summary struct {
		Note   string
		Period struct {
			Measures []struct {
				Measure  string
				Note     string
				ReadFrom []string `json:"read_from"`
			}
		}
	}
	whole := callTool[summary](t, client, session, "summary", map[string]any{"from": "2026-03-01", "to": "2026-03-03", "timezone": "UTC"})
	if m := whole.Period.Measures; len(m) != 2 || m[0].Note != "" || !strings.Contains(m[1].Note, "mixes methods") || len(m[1].ReadFrom) != 2 {
		t.Fatalf("whole = %+v", whole)
	}
	compared := callTool[summary](t, client, session, "summary", map[string]any{"from": "2026-03-01", "compare_from": "2026-03-02", "timezone": "UTC"})
	if !strings.Contains(compared.Note, "for spo2:") || compared.Period.Measures[1].Note != "" {
		t.Fatalf("compared = %+v", compared)
	}
}

func TestMCPReadsAKindsFieldsAndRecords(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		rawRow{kind: "health.heart_rate", id: "1", at: "2026-03-01T08:00:00Z", payload: map[string]any{"beats per minute": "60"}},
		rawRow{kind: "health.heart_rate", id: "2", at: "2026-03-01T09:00:00Z", payload: map[string]any{"beats per minute": "70"}},
		rawRow{kind: "health.heart_rate", id: "2", at: "2026-03-01T09:00:00Z", payload: map[string]any{"beats per minute": "72"}},
		rawRow{kind: "health.heart_rate", id: "3", at: "2026-03-01T09:00:00Z", payload: map[string]any{"beats per minute": "80", "at": map[string]any{"place": "x"}}},
		rawRow{kind: "health.heart_rate", id: "4", at: "2026-03-02T09:00:00Z", payload: map[string]any{"beats per minute": "99"}},
		rawRow{kind: "health.heart_rate", id: "4", at: "2026-03-02T09:00:00Z", deleted: true},
		rawRow{kind: "health.notes", id: "long-1", at: "2026-03-01T08:00:00Z", payload: map[string]any{"text": strings.Repeat("x", 20000)}},
		rawRow{kind: "health.notes", id: "long-2", at: "2026-03-01T09:00:00Z", payload: map[string]any{"text": strings.Repeat("y", 20000)}},
	)
	session := mcpSession(t, client, readToken(t, client, user.ID))

	kind := callTool[struct {
		Gives  []string
		Fields []struct {
			Path, Type string
			Records    int
		}
	}](t, client, session, "describe_kind", map[string]any{"source": "google-takeout", "kind": "health.heart_rate"})
	if len(kind.Gives) != 1 || len(kind.Fields) != 2 || kind.Fields[0].Path != `$."beats per minute"` || kind.Fields[0].Type != "number" || kind.Fields[0].Records != 3 || kind.Fields[1].Path != "$.at.place" {
		t.Fatalf("kind = %+v", kind)
	}

	type page struct {
		Records []struct {
			RecordID int64 `json:"record_id"`
			Payload  map[string]any
		}
		Next  string
		Notes []string
	}
	for order, want := range map[string]string{"": "80,72,60", "asc": "60,72,80"} {
		args := map[string]any{"source": "google-takeout", "kind": "health.heart_rate", "order": order, "limit": 1, "fields": []string{"beats per minute"}}
		var got []string
		for range 5 {
			p := callTool[page](t, client, session, "query_records", args)
			for _, r := range p.Records {
				got = append(got, r.Payload[`$."beats per minute"`].(string))
			}
			if args["cursor"] = p.Next; p.Next == "" {
				break
			}
		}
		if strings.Join(got, ",") != want {
			t.Errorf("order %q: %v", order, got)
		}
	}
	// A page is cut to a readable size.
	if p := callTool[page](t, client, session, "query_records", map[string]any{"source": "google-takeout", "kind": "health.notes"}); len(p.Records) != 1 || p.Next == "" {
		t.Fatalf("%d records", len(p.Records))
	}
	if p := callTool[page](t, client, session, "query_records", map[string]any{"source": "google-takeout", "kind": "health.heart_rate", "fields": []string{"nothing"}}); len(p.Notes) != 1 {
		t.Fatalf("notes = %v", p.Notes)
	}
}

func TestMCPSaysInPlainWordsWhatItCantDo(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	aWeek(t, client, user.ID)
	session := mcpSession(t, client, readToken(t, client, user.ID))

	for _, tt := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"query_records", map[string]any{"source": "google-takeout", "kind": "health.step"}, "the closest are health.steps"},
		{"query_records", map[string]any{"source": "takeout", "kind": "health.steps"}, "the sources are google-takeout, health_connect, strava"},
		{"describe_kind", map[string]any{"source": "strava", "kind": "health.steps"}, "but google-takeout does"},
		{"query_records", map[string]any{"source": "google-takeout", "kind": "health.steps", "from": "yesterday"}, "isn't a date"},
		{"query_records", map[string]any{"source": "google-takeout", "kind": "health.steps", "cursor": "x"}, "cursor"},
		{"query_records", map[string]any{"source": "google-takeout", "kind": "health.steps", "fields": []string{"$.[["}}, "describe_kind"},
		{"aggregate", map[string]any{"source": "google-takeout", "kind": "health.steps", "path": "$.[["}, "SQL/JSON path"},
		{"aggregate", map[string]any{"source": "google-takeout", "kind": "health.steps", "path": "missing"}, "matches no number in the 1 records"},
		{"aggregate", map[string]any{"measure": "step"}, "the measures are steps"},
		{"aggregate", map[string]any{"measure": "hrv"}, "holds no hrv"},
		{"aggregate", map[string]any{"measure": "steps", "origin": "Watch"}, "com.example.band"},
		{"aggregate", map[string]any{"measure": "steps", "bucket": "year"}, "unknown bucket"},
		{"aggregate", map[string]any{"measure": "steps", "bucket": "minute", "from": "2026-03-01", "to": "2026-03-03"}, "more than 400 buckets"},
		{"aggregate", map[string]any{"measure": "steps", "timezone": "Mars"}, "unknown timezone"},
		{"summary", map[string]any{"from": "2020-01-01", "to": "2026-01-01"}, "at most 400 days"},
		{"list_activities", map[string]any{"sport": "curling"}, "the sports are run"},
		{"list_sleep", map[string]any{"source": "strava"}, "they're from health_connect"},
		{"list_sleep", map[string]any{"limit": 1000}, "limit must be from 1 to 100"},
	} {
		got := refused(t, client, session, tt.tool, tt.args)
		if !strings.Contains(got, tt.want) || strings.Contains(got, "SQLSTATE") {
			t.Errorf("%s %v: %q doesn't say %q", tt.tool, tt.args, got, tt.want)
		}
	}
}

func TestMCPGivesTheNumbersOnlyACopyHolds(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		fitFile("file", "2024-03-02T06_00_00+00_00_PT25M0.25S_Walking.tcx", "2024-03-02T01:00:00Z", 19800),
		fitSession("walk", "walking", "2024-03-02T06:00:00Z", "2024-03-02T06:30:00Z", nil))
	session := mcpSession(t, client, readToken(t, client, user.ID))

	out := callTool[struct {
		Activities []struct {
			Steps  *float64
			Copies []struct {
				Steps  float64 `json:"steps"`
				Energy float64 `json:"energy_kcal"`
			} `json:"copies"`
		} `json:"activities"`
	}](t, client, session, "list_activities", map[string]any{"timezone": "UTC"})
	if len(out.Activities) != 1 || len(out.Activities[0].Copies) != 1 {
		t.Fatalf("activities = %+v", out)
	}
	if a := out.Activities[0]; a.Steps != nil || a.Copies[0].Steps != 2800 || a.Copies[0].Energy != 120.5 {
		t.Fatalf("activity = %+v", a)
	}
}

func TestMCPGivesAFitFileItsSessionsTimes(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	storeRows(t, client, user.ID,
		fitFile("file", "2024-03-09T06_00_00+00_00_PT25M0.25S_Walking.tcx", "2024-03-04T06:00:00Z", 433800),
		fitSession("walk", "walking", "2024-03-09T06:00:00Z", "2024-03-09T06:30:00Z", nil))
	session := mcpSession(t, client, readToken(t, client, user.ID))

	type item struct {
		RecordID int64 `json:"record_id"`
		Start    string
		End      string
	}
	type list struct{ Activities []item }
	on := func(date string) []item {
		return callTool[list](t, client, session, "list_activities", map[string]any{"timezone": "UTC", "from": date, "to": date}).Activities
	}
	if got := on("2024-03-04"); len(got) != 0 {
		t.Errorf("on the day its track begins = %+v", got)
	}
	got := on("2024-03-09")
	if len(got) != 1 || !strings.Contains(got[0].Start, "2024-03-09T06:00") || !strings.Contains(got[0].End, "2024-03-09T06:30") {
		t.Fatalf("on its day = %+v", got)
	}
	record := callTool[struct{ Activity *item }](t, client, session, "get_record", map[string]any{"timezone": "UTC", "record_id": got[0].RecordID})
	if record.Activity == nil || *record.Activity != got[0] {
		t.Errorf("record = %+v", record.Activity)
	}
}
