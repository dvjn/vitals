package actions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"

	"app/events"
	"app/measures"
)

type RawInput struct {
	Kind       string
	ExternalID string
	RecordedAt *time.Time
	Deleted    bool
	Payload    json.RawMessage
}

type RawResult struct {
	Created   int
	Updated   int
	Deleted   int
	Unchanged int
}

const deletedHash = "0000000000000000000000000000000000000000000000000000000000000000"

// StoreRawRecords stores a new revision of each record whose content differs
// from its latest revision, in a single transaction. It reads the latest
// revisions of the whole batch in one query and writes the new revisions in
// another, so a large archive stores in batches of thousands. A record that
// appears twice in a batch is compared with its earlier appearance. The days
// of what changed are noted in the same transaction, to be read into measures.
func StoreRawRecords(ctx context.Context, userID int64, source string, records []RawInput) (RawResult, error) {
	if len(records) == 0 {
		return RawResult{}, nil
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (RawResult, error) {
		latest, err := latestRevisions(ctx, userID, source, records)
		if err != nil {
			return RawResult{}, err
		}

		var result RawResult
		var rows []rawRow
		var changed []measures.Changed
		for _, record := range records {
			payload, hash, err := canonicalize(record)
			if err != nil {
				return RawResult{}, err
			}
			key := rawKey{record.Kind, record.ExternalID}
			last, exists := latest[key]
			switch {
			case exists && last.Hash == hash, !exists && record.Deleted:
				result.Unchanged++
				continue
			case record.Deleted:
				result.Deleted++
			case exists:
				result.Updated++
			default:
				result.Created++
			}
			revision := last.Revision + 1
			recordedAt := record.RecordedAt
			if record.Deleted && recordedAt == nil {
				// A tombstone keeps its record's time, so reading a span of
				// time finds it in place of the revisions it deletes.
				recordedAt = last.RecordedAt
			}
			changed = append(changed, measures.Changed{Kind: record.Kind, Before: last.RecordedAt, After: recordedAt})
			latest[key] = revisionHash{Revision: revision, Hash: hash, RecordedAt: recordedAt}
			rows = append(rows, rawRow{
				Kind: record.Kind, ExternalID: record.ExternalID, Revision: revision,
				Deleted: record.Deleted, Payload: payload, ContentHash: hash, RecordedAt: recordedAt,
			})
		}

		if len(rows) == 0 {
			return result, nil
		}
		if err := insertRevisions(ctx, userID, source, rows); err != nil {
			return RawResult{}, err
		}
		if err := measures.MarkStale(ctx, userID, source, changed); err != nil {
			return RawResult{}, err
		}
		return result, event.Dispatch(ctx, events.RecordsStored{UserID: userID})
	})
}

type rawKey struct{ Kind, ExternalID string }

type revisionHash struct {
	Revision   int
	Hash       string
	RecordedAt *time.Time
}

// latestRevisions is the latest revision and content hash of each of the
// records already stored.
func latestRevisions(ctx context.Context, userID int64, source string, records []RawInput) (map[rawKey]revisionHash, error) {
	type lookup struct {
		K string `json:"k"`
		E string `json:"e"`
	}
	seen := make(map[rawKey]bool, len(records))
	keys := make([]lookup, 0, len(records))
	for _, r := range records {
		key := rawKey{r.Kind, r.ExternalID}
		if !seen[key] {
			seen[key] = true
			keys = append(keys, lookup{r.Kind, r.ExternalID})
		}
	}
	encoded, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}

	type stored struct {
		Kind        string
		ExternalID  string
		Revision    int
		ContentHash string
		RecordedAt  *time.Time
	}
	rows, err := db.Select[stored](ctx, `
		select distinct on (kind, external_id) kind, external_id, revision, content_hash, recorded_at
		from raw_records
		where user_id = ? and source = ?
			and (kind, external_id) in (select r.k, r.e from jsonb_to_recordset(?::jsonb) as r(k text, e text))
		order by kind, external_id, revision desc`,
		userID, source, string(encoded))
	if err != nil {
		return nil, err
	}

	latest := make(map[rawKey]revisionHash, len(keys))
	for _, row := range rows {
		latest[rawKey{row.Kind, row.ExternalID}] = revisionHash{Revision: row.Revision, Hash: row.ContentHash, RecordedAt: row.RecordedAt}
	}
	return latest, nil
}

type rawRow struct {
	Kind        string          `json:"kind"`
	ExternalID  string          `json:"external_id"`
	Revision    int             `json:"revision"`
	Deleted     bool            `json:"deleted"`
	Payload     json.RawMessage `json:"payload"`
	ContentHash string          `json:"content_hash"`
	RecordedAt  *time.Time      `json:"recorded_at"`
}

// insertRevisions writes the rows in one statement. A deleted record's
// payload is JSON null, which jsonb_to_recordset reads as SQL null.
func insertRevisions(ctx context.Context, userID int64, source string, rows []rawRow) error {
	encoded, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		insert into raw_records (user_id, source, kind, external_id, revision, deleted, payload, content_hash, recorded_at, created_at)
		select ?, ?, r.kind, r.external_id, r.revision, r.deleted, coalesce(r.payload, 'null'::jsonb), r.content_hash, r.recorded_at, ?
		from jsonb_to_recordset(?::jsonb) as r(kind text, external_id text, revision int, deleted bool, payload jsonb, content_hash text, recorded_at timestamptz)`,
		userID, source, date.Now(ctx), string(encoded))
	return err
}

func canonicalize(record RawInput) (json.RawMessage, string, error) {
	if record.Deleted {
		return json.RawMessage("null"), deletedHash, nil
	}

	decoder := json.NewDecoder(bytes.NewReader(record.Payload))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, "", err
	}

	canonical, err := json.Marshal(value)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(canonical)

	return canonical, hex.EncodeToString(sum[:]), nil
}
