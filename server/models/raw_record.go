package models

import (
	"encoding/json"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// RawRecord is one revision of a record exactly as a source sent it; rows are never updated.
type RawRecord struct {
	model.Model

	ID          int64                    `json:"id"`
	UserID      int64                    `json:"user_id"`
	Source      string                   `json:"source"`
	Kind        string                   `json:"kind"`
	ExternalID  string                   `json:"external_id"`
	Revision    int                      `json:"revision"`
	Deleted     bool                     `json:"deleted"`
	Payload     db.JSON[json.RawMessage] `json:"payload"`
	ContentHash string                   `json:"content_hash"`
	RecordedAt  *time.Time               `json:"recorded_at"`
	CreatedAt   time.Time                `json:"created_at"`
}
