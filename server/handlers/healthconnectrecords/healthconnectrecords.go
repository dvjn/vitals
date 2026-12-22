package healthconnectrecords

import (
	"bytes"
	"fmt"
	"regexp"
	"time"

	"encoding/json"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Source is the source Health Connect's records are stored under.
const Source = "health_connect"

// MaxBatch is the most records and deletions one request takes.
const MaxBatch = 5000

// Batch is a request's records and deletions.
type Batch struct {
	Records []Record   `json:"records"`
	Deleted []Deletion `json:"deleted"`
}

// Record is one Health Connect record as the app read it.
type Record struct {
	Kind       string          `json:"kind"`
	ID         string          `json:"id"`
	RecordedAt string          `json:"recorded_at"`
	Record     json.RawMessage `json:"record"`
}

// Deletion is a record Health Connect reports deleted.
type Deletion struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

var kindName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Store stores a batch of Health Connect records in the raw store, a
// revision each for records that are new or changed and a tombstone for each
// deletion of a record it holds, and answers what that did. Sending a batch
// again changes nothing.
func Store(r *web.Request) *web.Response {
	batch, err := r.JSON[Batch]()
	if err != nil {
		return web.Fail(err)
	}
	inputs, invalid := check(batch)
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}
	result, err := actions.StoreRawRecords(r, models.CurrentUser(r).ID, Source, inputs)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]int{
		"created":   result.Created,
		"changed":   result.Updated,
		"unchanged": result.Unchanged,
		"deleted":   result.Deleted,
	})
}

// check turns the batch into the raw store's input, records first, or names
// what's wrong with it, at most a few errors.
func check(batch Batch) ([]actions.RawInput, validation.Errors) {
	var invalid validation.Errors
	fail := func(field, format string, args ...any) {
		if len(invalid) < 20 {
			invalid.Add(field, fmt.Sprintf(format, args...))
		}
	}
	if n := len(batch.Records) + len(batch.Deleted); n > MaxBatch {
		fail("records", "A batch holds at most %d records and deletions; this one has %d.", MaxBatch, n)
		return nil, invalid
	}
	inputs := make([]actions.RawInput, 0, len(batch.Records)+len(batch.Deleted))
	for i, rec := range batch.Records {
		field := fmt.Sprintf("records.%d", i)
		if !kindName.MatchString(rec.Kind) {
			fail(field+".kind", "The kind must be a record type in snake case, such as heart_rate.")
		}
		if rec.ID == "" || len(rec.ID) > 255 {
			fail(field+".id", "The id must be the record's metadata.id.")
		}
		at, err := time.Parse(time.RFC3339Nano, rec.RecordedAt)
		if err != nil {
			fail(field+".recorded_at", "The recorded_at must be an RFC 3339 time.")
		}
		if trimmed := bytes.TrimSpace(rec.Record); len(trimmed) == 0 || trimmed[0] != '{' {
			fail(field+".record", "The record must be a JSON object.")
		}
		at = at.UTC()
		inputs = append(inputs, actions.RawInput{Kind: rec.Kind, ExternalID: rec.ID, RecordedAt: &at, Payload: rec.Record})
	}
	for i, del := range batch.Deleted {
		field := fmt.Sprintf("deleted.%d", i)
		if !kindName.MatchString(del.Kind) {
			fail(field+".kind", "The kind must be a record type in snake case, such as heart_rate.")
		}
		if del.ID == "" || len(del.ID) > 255 {
			fail(field+".id", "The id must be the record's metadata.id.")
		}
		inputs = append(inputs, actions.RawInput{Kind: del.Kind, ExternalID: del.ID, Deleted: true})
	}
	return inputs, invalid
}
