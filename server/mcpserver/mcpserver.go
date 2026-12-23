// Package mcpserver is the app's MCP server: read-only tools over a person's
// warehouse, served over streamable HTTP to clients holding an access token
// with the health:read scope. Its tools return stored values and plain
// aggregates of them, never scores.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/activities"
	"app/models"
	"app/warehouse"
)

// Handler serves MCP for the person the request's token was issued to. Each
// request is answered on its own, without a session.
func Handler() http.Handler {
	return mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		user := models.CurrentUser(r.Context())
		if user == nil {
			return nil
		}
		return newServer(user.ID)
	}, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// The app runs behind a proxy, and tokens, not the Host header,
		// guard it.
		DisableLocalhostProtection: true,
	})
}

func newServer(userID int64) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "vitals", Title: "Vitals", Version: "1"}, &mcp.ServerOptions{
		Instructions: "Vitals is a personal health data warehouse. Records are kept as their sources sent them, " +
			"by source and kind. Start with list_kinds to see what's held and when, then read records with " +
			"query_records, activities with list_activities, and daily sums, means, lows and highs with daily_aggregates.",
	})
	t := tools{userID: userID}
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_kinds",
		Title:       "List kinds",
		Description: "Lists every source and kind of record held, with how many rows the store keeps of each (revisions and deletions included) and the first and last time a record of it was recorded.",
		Annotations: readOnly,
	}, t.listKinds)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "query_records",
		Title:       "Query records",
		Description: "Reads one kind's records recorded in a time range, oldest first, each as its latest revision with its payload exactly as the source sent it. Deleted records are left out. Pass the returned next cursor to read the following page.",
		Annotations: readOnly,
	}, t.queryRecords)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_activities",
		Title:       "List activities",
		Description: "Lists recorded activities (runs, walks, rides and others) newest first, each with its sport, start, times, distance, ascent and heart rate as its file holds them.",
		Annotations: readOnly,
	}, t.listActivities)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "daily_aggregates",
		Title:       "Daily aggregates",
		Description: "Aggregates one kind's numeric values per day over a range of days in a timezone: count, sum, avg, min and max. Name the value as a top-level payload field, or as an SQL/JSON path for nested or repeated values (such as $.samples[*].beatsPerMinute); with neither, it counts records. Days without values are left out.",
		Annotations: readOnly,
	}, t.dailyAggregates)
	return server
}

type tools struct {
	userID int64
}

type noInput struct{}

type kindsOutput struct {
	Kinds []warehouse.KindCount `json:"kinds"`
}

func (t tools) listKinds(ctx context.Context, _ *mcp.CallToolRequest, _ noInput) (*mcp.CallToolResult, kindsOutput, error) {
	kinds, err := warehouse.Counts(ctx, t.userID)
	return nil, kindsOutput{Kinds: kinds}, err
}

type recordsInput struct {
	Source string `json:"source" jsonschema:"the source, as list_kinds names it"`
	Kind   string `json:"kind" jsonschema:"the kind, as list_kinds names it"`
	From   string `json:"from" jsonschema:"start of the range, inclusive: an RFC 3339 time or a date (UTC midnight)"`
	To     string `json:"to" jsonschema:"end of the range, exclusive: an RFC 3339 time or a date (UTC midnight)"`
	Cursor string `json:"cursor,omitempty" jsonschema:"the next cursor of the previous page"`
	Limit  int    `json:"limit,omitempty" jsonschema:"records per page, 1 to 500; 100 when not given"`
}

func (t tools) queryRecords(ctx context.Context, _ *mcp.CallToolRequest, in recordsInput) (*mcp.CallToolResult, warehouse.Page, error) {
	from, to, err := timeRange(in.From, in.To)
	if err != nil {
		return nil, warehouse.Page{}, err
	}
	limit, err := limitOf(in.Limit, 100, 500)
	if err != nil {
		return nil, warehouse.Page{}, err
	}
	page, err := warehouse.Records(ctx, t.userID, in.Source, in.Kind, from, to, in.Cursor, limit)
	return nil, page, err
}

type activitiesInput struct {
	From  string `json:"from,omitempty" jsonschema:"earliest start, inclusive: an RFC 3339 time or a date (UTC midnight); all time when not given"`
	To    string `json:"to,omitempty" jsonschema:"latest start, exclusive: an RFC 3339 time or a date (UTC midnight); now when not given"`
	Limit int    `json:"limit,omitempty" jsonschema:"most activities to list, 1 to 200; 20 when not given"`
}

type activitiesOutput struct {
	Activities []activities.Activity `json:"activities"`
}

func (t tools) listActivities(ctx context.Context, _ *mcp.CallToolRequest, in activitiesInput) (*mcp.CallToolResult, activitiesOutput, error) {
	from, to := time.Unix(0, 0).UTC(), time.Now().Add(24*time.Hour)
	var err error
	if in.From != "" {
		if from, err = parseTime(in.From); err != nil {
			return nil, activitiesOutput{}, fmt.Errorf("from: %w", err)
		}
	}
	if in.To != "" {
		if to, err = parseTime(in.To); err != nil {
			return nil, activitiesOutput{}, fmt.Errorf("to: %w", err)
		}
	}
	limit, err := limitOf(in.Limit, 20, 200)
	if err != nil {
		return nil, activitiesOutput{}, err
	}
	kinds, err := warehouse.Kinds(ctx, t.userID)
	if err != nil {
		return nil, activitiesOutput{}, err
	}
	var sources []string
	for _, k := range kinds {
		if k.Kind == "activity_file" {
			sources = append(sources, k.Source)
		}
	}
	list, err := activities.Between(ctx, t.userID, sources, from, to, limit)
	return nil, activitiesOutput{Activities: list}, err
}

type aggregatesInput struct {
	Source   string `json:"source" jsonschema:"the source, as list_kinds names it"`
	Kind     string `json:"kind" jsonschema:"the kind, as list_kinds names it"`
	Field    string `json:"field,omitempty" jsonschema:"a top-level payload field holding a number, such as count"`
	Path     string `json:"path,omitempty" jsonschema:"an SQL/JSON path to the values, such as $.samples[*].beatsPerMinute, in place of field"`
	First    string `json:"first" jsonschema:"the first day, a date such as 2026-01-01"`
	Last     string `json:"last" jsonschema:"the last day, inclusive, a date such as 2026-01-31; at most 400 days after first"`
	Timezone string `json:"timezone,omitempty" jsonschema:"the IANA timezone days are in, such as Europe/London; UTC when not given"`
}

type aggregatesOutput struct {
	Days []warehouse.DayAggregate `json:"days"`
}

func (t tools) dailyAggregates(ctx context.Context, _ *mcp.CallToolRequest, in aggregatesInput) (*mcp.CallToolResult, aggregatesOutput, error) {
	loc := time.UTC
	if in.Timezone != "" {
		var err error
		if loc, err = time.LoadLocation(in.Timezone); err != nil {
			return nil, aggregatesOutput{}, fmt.Errorf("unknown timezone %q", in.Timezone)
		}
	}
	path := in.Path
	switch {
	case in.Field != "" && in.Path != "":
		return nil, aggregatesOutput{}, errors.New("give field or path, not both")
	case in.Field != "":
		path = warehouse.FieldPath(in.Field)
	}
	days, err := warehouse.DailyAggregates(ctx, t.userID, in.Source, in.Kind, path, in.First, in.Last, loc)
	return nil, aggregatesOutput{Days: days}, err
}

func timeRange(from, to string) (time.Time, time.Time, error) {
	start, err := parseTime(from)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("from: %w", err)
	}
	end, err := parseTime(to)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("to: %w", err)
	}
	if !end.After(start) {
		return time.Time{}, time.Time{}, errors.New("to must be after from")
	}
	return start, end, nil
}

func parseTime(value string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.DateOnly, value); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("%q isn't an RFC 3339 time or a date", value)
}

func limitOf(given, fallback, most int) (int, error) {
	switch {
	case given == 0:
		return fallback, nil
	case given < 1 || given > most:
		return 0, fmt.Errorf("limit must be from 1 to %d", most)
	}
	return given, nil
}
