package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// OAuthClient is an app that registered with the authorization server.
type OAuthClient struct {
	model.Model

	ID           int64             `json:"id"`
	ClientID     string            `json:"client_id"`
	Name         string            `json:"name"`
	RedirectURIs db.JSON[[]string] `json:"redirect_uris" db:"redirect_uris"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

func (OAuthClient) TableName() string { return "oauth_clients" }

// OAuthGrant is a person's approval of an app for some scopes. Codes and
// tokens are issued under it, and removing it revokes them all.
type OAuthGrant struct {
	model.Model

	ID            int64      `json:"id"`
	UserID        int64      `json:"user_id"`
	OAuthClientID int64      `json:"oauth_client_id" db:"oauth_client_id"`
	Scopes        string     `json:"scopes"`
	LastUsedAt    *time.Time `json:"last_used_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (OAuthGrant) TableName() string { return "oauth_grants" }
