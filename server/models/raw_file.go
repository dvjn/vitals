package models

import (
	"time"

	"go.laravel.com/model"
)

// RawFile is a source's original file, stored once per person under its
// SHA-256; raw records name it by that hash.
type RawFile struct {
	model.Model

	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	SHA256    string    `json:"sha256" db:"sha256"`
	Size      int64     `json:"size"`
	MediaType string    `json:"media_type"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}
