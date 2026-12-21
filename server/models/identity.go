package models

import (
	"time"

	"go.laravel.com/model"
)

// UserIdentity is an account as an OpenID Connect provider knows it.
type UserIdentity struct {
	model.Model

	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Issuer    string    `json:"issuer"`
	Subject   string    `json:"subject"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
