package feature_test

import (
	"encoding/json"
	"io"
	"net/http"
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

func TestMCPToolsReadThePersonsWarehouse(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	someoneElse := client.Create(factories.User)
	storeRows(t, client, user.ID,
		rawRow{kind: "health.heart_rate", id: "hr-1", at: "2026-03-01T08:00:00Z", payload: map[string]any{"beats per minute": "60"}},
		rawRow{kind: "health.heart_rate", id: "hr-2", at: "2026-03-01T09:00:00Z", payload: map[string]any{"beats per minute": "70"}},
		rawRow{kind: "health.heart_rate", id: "hr-3", at: "2026-03-02T08:00:00Z", payload: map[string]any{"beats per minute": "80"}},
		rawRow{kind: "health.heart_rate", id: "hr-2", at: "2026-03-01T09:00:00Z", payload: map[string]any{"beats per minute": "72"}},
		rawRow{kind: "health.heart_rate", id: "hr-4", at: "2026-03-02T09:00:00Z", payload: map[string]any{"beats per minute": "99"}},
		rawRow{kind: "health.heart_rate", id: "hr-4", at: "2026-03-02T09:00:00Z", deleted: true},
	)
	storeRows(t, client, someoneElse.ID,
		rawRow{kind: "health.heart_rate", id: "hr-x", at: "2026-03-01T08:00:00Z", payload: map[string]any{"beats per minute": "150"}},
	)
	storeActivityFile(t, client, user.ID, strings.Repeat("a", 64), 5000, false)

	session := mcpSession(t, client, readToken(t, client, user.ID))

	tools, err := session.ListTools(client.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	if strings.Join(names, ",") != "daily_aggregates,list_activities,list_kinds,query_records" {
		t.Fatalf("tools = %v", names)
	}

	kinds := callTool[struct {
		Kinds []struct {
			Source, Kind string
			Rows         int
		}
	}](t, client, session, "list_kinds", nil)
	if len(kinds.Kinds) != 2 || kinds.Kinds[0].Kind != "health.heart_rate" || kinds.Kinds[0].Rows != 6 {
		t.Fatalf("kinds = %+v", kinds)
	}

	type page struct {
		Records []struct {
			ID       string
			Revision int
			Payload  map[string]any
		}
		Next string
	}
	args := map[string]any{"source": "google-takeout", "kind": "health.heart_rate", "from": "2026-03-01", "to": "2026-03-03", "limit": 2}
	first := callTool[page](t, client, session, "query_records", args)
	if len(first.Records) != 2 || first.Records[0].ID != "hr-1" || first.Records[1].ID != "hr-2" ||
		first.Records[1].Revision != 2 || first.Records[1].Payload["beats per minute"] != "72" || first.Next == "" {
		t.Fatalf("first page = %+v", first)
	}
	args["cursor"] = first.Next
	second := callTool[page](t, client, session, "query_records", args)
	if len(second.Records) != 1 || second.Records[0].ID != "hr-3" || second.Next != "" {
		t.Fatalf("second page = %+v", second)
	}

	days := callTool[struct {
		Days []struct {
			Date               string
			Count              int
			Sum, Avg, Min, Max float64
		}
	}](t, client, session, "daily_aggregates", map[string]any{
		"source": "google-takeout", "kind": "health.heart_rate", "field": "beats per minute",
		"first": "2026-03-01", "last": "2026-03-03",
	})
	if len(days.Days) != 2 || days.Days[0].Date != "2026-03-01" || days.Days[0].Count != 2 ||
		days.Days[0].Sum != 132 || days.Days[0].Avg != 66 || days.Days[0].Min != 60 || days.Days[0].Max != 72 ||
		days.Days[1].Count != 1 || days.Days[1].Max != 80 {
		t.Fatalf("days = %+v", days)
	}

	// Days fall in the timezone: in Honolulu, 08:00 and 09:00 UTC on 1 March are on 28 February.
	counted := callTool[struct {
		Days []struct {
			Date  string
			Count int
		}
	}](t, client, session, "daily_aggregates", map[string]any{
		"source": "google-takeout", "kind": "health.heart_rate",
		"first": "2026-02-28", "last": "2026-03-02", "timezone": "Pacific/Honolulu",
	})
	if len(counted.Days) != 2 || counted.Days[0].Date != "2026-02-28" || counted.Days[0].Count != 2 ||
		counted.Days[1].Date != "2026-03-01" || counted.Days[1].Count != 1 {
		t.Fatalf("counted = %+v", counted)
	}

	activities := callTool[struct {
		Activities []struct {
			Sport     string
			DistanceM float64 `json:"distance_m"`
		}
	}](t, client, session, "list_activities", nil)
	if len(activities.Activities) != 1 || activities.Activities[0].DistanceM != 5000 {
		t.Fatalf("activities = %+v", activities)
	}
}

func TestMCPToolsReportBadArguments(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	session := mcpSession(t, client, readToken(t, client, user.ID))

	res, err := session.CallTool(client.Context(), &mcp.CallToolParams{Name: "query_records", Arguments: map[string]any{
		"source": "google-takeout", "kind": "health.heart_rate", "from": "yesterday", "to": "2026-03-03",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "isn't an RFC 3339 time") {
		t.Fatalf("result = %+v", res)
	}
}

func TestAWriteOnlyTokenCantUseMCP(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Phone", appRedirect)
	token := authorized(t, client.ActingAs(&user), clientID, "health:write")["access_token"].(string)

	mcpPing(client.NewBrowser(), token).AssertForbidden().AssertHeaderContains("WWW-Authenticate", `error="insufficient_scope"`)
}
