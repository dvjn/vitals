package models

import (
	"encoding/json"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// The states of a connection.
const (
	// ConnectionConnected syncs on schedule.
	ConnectionConnected = "connected"
	// ConnectionNotLinked holds tokens for an account the provider hasn't set
	// up for its API yet; each sync checks again.
	ConnectionNotLinked = "not_linked"
	// ConnectionRelink holds tokens the provider refuses; it syncs again only
	// once the person connects again.
	ConnectionRelink = "relink"
)

// Connection is a person's link to a provider's API, which the server syncs
// into the raw store. Each person has at most one per provider.
type Connection struct {
	model.Model

	ID             int64                    `json:"id"`
	UserID         int64                    `json:"user_id"`
	Provider       string                   `json:"provider"`
	ProviderUserID *string                  `json:"provider_user_id"`
	AccessToken    crypt.Encrypted[string]  `json:"-"`
	RefreshToken   *crypt.Encrypted[string] `json:"-"`
	TokenExpiresAt *time.Time               `json:"token_expires_at"`
	Scopes         string                   `json:"scopes"`
	Status         string                   `json:"status"`
	// Cursors holds where the sync of each of the provider's data types has
	// got to, by data type, in the provider's own shape.
	Cursors       db.JSON[map[string]json.RawMessage] `json:"-"`
	SyncStartedAt *time.Time                          `json:"sync_started_at"`
	LastSyncAt    *time.Time                          `json:"last_sync_at"`
	LastError     *string                             `json:"last_error"`
	CreatedAt     time.Time                           `json:"created_at"`
	UpdatedAt     time.Time                           `json:"updated_at"`
}
