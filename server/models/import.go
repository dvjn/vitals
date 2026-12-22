package models

import (
	"time"

	"go.laravel.com/model"
)

// The states of an import, in the order it goes through them.
const (
	ImportQueued  = "queued"
	ImportRunning = "running"
	ImportDone    = "done"
	ImportFailed  = "failed"
)

// Import is an archive a person uploaded and what reading it into the raw
// store did: how many records it created, updated, deleted or found
// unchanged, how many entries it skipped, and how many activity files it
// kept without being able to read them.
type Import struct {
	model.Model

	ID         int64      `json:"id"`
	UserID     int64      `json:"user_id"`
	Kind       string     `json:"kind"`
	Name       string     `json:"name"`
	Size       int64      `json:"size"`
	Path       string     `json:"-"`
	Status     string     `json:"status"`
	Created    int        `json:"created"`
	Updated    int        `json:"updated"`
	Deleted    int        `json:"deleted"`
	Unchanged  int        `json:"unchanged"`
	Skipped    int        `json:"skipped"`
	Unreadable int        `json:"unreadable"`
	Error      *string    `json:"error"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}
