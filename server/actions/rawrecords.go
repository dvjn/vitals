package actions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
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
// appears twice in a batch is compared with its earlier appearance.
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
		months := map[monthKey]*monthCount{}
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
			latest[key] = revisionHash{Revision: revision, Hash: hash}
			count := monthOf(months, record)
			count.Rows++
			switch {
			case !exists:
				count.Records++
			case record.Deleted:
				count.Deleted++
			case last.Hash == deletedHash:
				count.Deleted--
			}
			rows = append(rows, rawRow{
				Kind: record.Kind, ExternalID: record.ExternalID, Revision: revision,
				Deleted: record.Deleted, Payload: payload, ContentHash: hash, RecordedAt: record.RecordedAt,
			})
		}

		if err := insertRevisions(ctx, userID, source, rows); err != nil {
			return RawResult{}, err
		}
		return result, countMonths(ctx, userID, source, months)
	})
}

type monthKey struct {
	Kind  string
	Month int
}

type monthCount struct {
	Kind    string `json:"kind"`
	Month   int    `json:"month"`
	Rows    int    `json:"rows"`
	Records int    `json:"records"`
	Deleted int    `json:"deleted"`
}

// undated is the month of a row without a time.
const undated = -1

// monthOf is the count of the record's kind in the month it was recorded in,
// months counting from year 0 in UTC.
func monthOf(months map[monthKey]*monthCount, record RawInput) *monthCount {
	month := undated
	if record.RecordedAt != nil {
		at := record.RecordedAt.UTC()
		month = at.Year()*12 + int(at.Month()) - 1
	}
	key := monthKey{record.Kind, month}
	if months[key] == nil {
		months[key] = &monthCount{Kind: record.Kind, Month: month}
	}
	return months[key]
}

// countMonths adds the batch's rows to the counts of rows by kind and month
// (raw_record_months), which answer how much the store holds without reading
// it.
func countMonths(ctx context.Context, userID int64, source string, months map[monthKey]*monthCount) error {
	if len(months) == 0 {
		return nil
	}
	counts := make([]*monthCount, 0, len(months))
	for _, count := range months {
		counts = append(counts, count)
	}
	// In one order every time, so two batches at once can't deadlock.
	sort.Slice(counts, func(i, j int) bool {
		if counts[i].Kind != counts[j].Kind {
			return counts[i].Kind < counts[j].Kind
		}
		return counts[i].Month < counts[j].Month
	})
	encoded, err := json.Marshal(counts)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		insert into raw_record_months (user_id, source, kind, month, rows, records, deleted)
		select ?, ?, c.kind, c.month, c.rows, c.records, c.deleted
		from jsonb_to_recordset(?::jsonb) as c(kind text, month int, rows int, records int, deleted int)
		order by c.kind, c.month
		on conflict (user_id, source, kind, month) do update set
			rows = raw_record_months.rows + excluded.rows,
			records = raw_record_months.records + excluded.records,
			deleted = raw_record_months.deleted + excluded.deleted`,
		userID, source, string(encoded))
	return err
}

type rawKey struct{ Kind, ExternalID string }

type revisionHash struct {
	Revision int
	Hash     string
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
	}
	rows, err := db.Select[stored](ctx, `
		select distinct on (kind, external_id) kind, external_id, revision, content_hash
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
		latest[rawKey{row.Kind, row.ExternalID}] = revisionHash{Revision: row.Revision, Hash: row.ContentHash}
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
	if len(rows) == 0 {
		return nil
	}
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

// RawKind is how many records of one kind a person holds from a source: the
// records whose latest revision is current, those deleted, every revision
// stored, and the latest time any of them was recorded at.
type RawKind struct {
	Source           string     `json:"source"`
	Kind             string     `json:"kind"`
	Records          int        `json:"records"`
	Deleted          int        `json:"deleted"`
	Revisions        int        `json:"revisions"`
	LatestRecordedAt *time.Time `json:"latest_recorded_at"`
}

// RawKinds counts a person's raw records by source and kind, from the counts
// kept as rows are stored.
func RawKinds(ctx context.Context, userID int64) ([]RawKind, error) {
	return db.Select[RawKind](ctx, `
		select m.source, m.kind,
			sum(m.records) - sum(m.deleted) as records,
			sum(m.deleted) as deleted,
			sum(m.rows) as revisions,
			(select max(r.recorded_at) from raw_records r
				where r.user_id = ? and r.source = m.source and r.kind = m.kind) as latest_recorded_at
		from raw_record_months m
		where m.user_id = ?
		group by m.source, m.kind
		order by m.source, m.kind`, userID, userID)
}
