// Package providers lists the providers a person can connect.
package providers

import (
	"context"
	"net/url"
	"slices"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/connections"
	"app/connections/googlehealth"
	"app/models"
)

// All is every provider, in the order they're offered.
var All = []connections.Provider{
	googlehealth.Provider{},
}

// Find is the provider by its ID, or nil.
func Find(id string) connections.Provider {
	for _, p := range All {
		if p.ID() == id {
			return p
		}
	}
	return nil
}

// Available is the providers the environment configures, which people can
// connect.
func Available(ctx context.Context) []connections.Provider {
	var available []connections.Provider
	for _, p := range All {
		if p.OAuth(ctx) != nil {
			available = append(available, p)
		}
	}
	return available
}

// Entry is a provider as a person sees it on their Connections: whether
// they connected it, and how its syncs go.
type Entry struct {
	Provider   string     `json:"provider"`
	Name       string     `json:"name"`
	Connected  bool       `json:"connected"`
	Status     *string    `json:"status"`
	Syncing    bool       `json:"syncing"`
	LastSyncAt *time.Time `json:"last_sync_at"`
	LastError  *string    `json:"last_error"`
	LinkURL    string     `json:"link_url"`
}

// Entries is each provider the person can connect or has connected, the
// link to connect it sending them back to returnTo.
func Entries(ctx context.Context, userID int64, returnTo string) ([]Entry, error) {
	conns, err := model.Query[models.Connection]().WhereEq("user_id", userID).Get(ctx)
	if err != nil {
		return nil, err
	}
	entries := []Entry{}
	for _, p := range All {
		i := slices.IndexFunc(conns, func(c models.Connection) bool { return c.Provider == p.ID() })
		if i < 0 && p.OAuth(ctx) == nil {
			continue
		}
		entry := Entry{
			Provider: p.ID(), Name: p.Name(),
			LinkURL: config.From(ctx).App.URL + "/connections/" + p.ID() + "/link?" + url.Values{"return_to": {returnTo}}.Encode(),
		}
		if i >= 0 {
			conn := conns[i]
			entry.Connected, entry.Status = true, &conn.Status
			entry.Syncing = connections.Syncing(ctx, &conn)
			entry.LastSyncAt, entry.LastError = conn.LastSyncAt, conn.LastError
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// Connection is the person's connection to the provider, or nil.
func Connection(ctx context.Context, userID int64, provider string) (*models.Connection, error) {
	conn, err := model.Query[models.Connection]().WhereEq("user_id", userID).WhereEq("provider", provider).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	return &conn, err
}
