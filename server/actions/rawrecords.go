package actions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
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

// StoreRawRecords stores a new revision of each record whose content differs from its latest revision.
func StoreRawRecords(ctx context.Context, userID int64, source string, records []RawInput) (RawResult, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (RawResult, error) {
		var result RawResult

		for _, record := range records {
			outcome, err := storeRawRecord(ctx, userID, source, record)
			if err != nil {
				return RawResult{}, err
			}

			switch outcome {
			case outcomeCreated:
				result.Created++
			case outcomeUpdated:
				result.Updated++
			case outcomeDeleted:
				result.Deleted++
			default:
				result.Unchanged++
			}
		}

		return result, nil
	})
}

type outcome int

const (
	outcomeUnchanged outcome = iota
	outcomeCreated
	outcomeUpdated
	outcomeDeleted
)

func storeRawRecord(ctx context.Context, userID int64, source string, record RawInput) (outcome, error) {
	payload, hash, err := canonicalize(record)
	if err != nil {
		return outcomeUnchanged, err
	}

	latest, err := model.Query[models.RawRecord]().
		WhereEq("user_id", userID).
		WhereEq("source", source).
		WhereEq("kind", record.Kind).
		WhereEq("external_id", record.ExternalID).
		OrderByDesc("revision").
		First(ctx)
	exists := err == nil
	if err != nil && !db.IsNotFound(err) {
		return outcomeUnchanged, err
	}

	if exists && latest.ContentHash == hash {
		return outcomeUnchanged, nil
	}
	if !exists && record.Deleted {
		return outcomeUnchanged, nil
	}

	revision := 1
	if exists {
		revision = latest.Revision + 1
	}

	err = model.Create(ctx, &models.RawRecord{
		UserID:      userID,
		Source:      source,
		Kind:        record.Kind,
		ExternalID:  record.ExternalID,
		Revision:    revision,
		Deleted:     record.Deleted,
		Payload:     db.NewJSON(payload),
		ContentHash: hash,
		RecordedAt:  record.RecordedAt,
	})
	if err != nil {
		return outcomeUnchanged, err
	}

	switch {
	case record.Deleted:
		return outcomeDeleted, nil
	case exists:
		return outcomeUpdated, nil
	default:
		return outcomeCreated, nil
	}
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
