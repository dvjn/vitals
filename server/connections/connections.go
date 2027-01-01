// Package connections links a person's accounts at providers whose APIs the
// server syncs from, holds their tokens, and runs their syncs.
package connections

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/str"
	"golang.org/x/oauth2"

	"app/actions"
	"app/models"
)

// Provider is a service whose API the server syncs a person's data from.
type Provider interface {
	// ID names the provider in URLs and on connections, and is the source
	// its records are stored under.
	ID() string
	Name() string
	// OAuth is the provider's OAuth client, redirecting to CallbackURL, or
	// nil when the environment doesn't configure one.
	OAuth(ctx context.Context) *oauth2.Config
	// AuthOptions are the parameters the provider's authorization request
	// takes beyond state and PKCE.
	AuthOptions() []oauth2.AuthCodeOption
	// Identify is the person's ID at the provider, or ErrNotLinked.
	Identify(ctx context.Context, tokens *Tokens) (string, error)
	// Sync reads the person's data into the raw store until it's done or the
	// run's deadline passes, and says whether data remains for another run.
	// An Incomplete error says part of it couldn't be read; the rest goes on.
	Sync(ctx context.Context, run *Run) (more bool, err error)
	// Revoke revokes the access a token holds, at the provider.
	Revoke(ctx context.Context, token string) error
}

// ErrNotLinked is a provider's answer for an account it hasn't set up for
// its API.
var ErrNotLinked = errors.New("connections: the account isn't linked at the provider")

// ErrNotEnabled is a provider refusing the server itself, whose own project
// there hasn't its API enabled. Whoever runs the server can put it right.
var ErrNotEnabled = errors.New("connections: the provider's API isn't enabled for this server")

// ErrStopped is a sync that stopped partway because its worker was told to
// stop; the next run goes on from there.
var ErrStopped = errors.New("connections: the worker was told to stop")

// Incomplete is a sync that read some of the person's data and not the rest,
// which it names in words for them.
type Incomplete struct{ Missing []string }

func (e *Incomplete) Error() string {
	return "connections: couldn't sync " + strings.Join(e.Missing, ", ")
}

// message is the error in words for the person.
func (e *Incomplete) message() string {
	n := len(e.Missing)
	names, again := e.Missing[0], "They'll"
	switch {
	case n == 1 && !strings.HasSuffix(names, "s"):
		again = "It'll"
	case n == 2:
		names += " and " + e.Missing[1]
	case n == 3:
		names += ", " + e.Missing[1] + " and " + e.Missing[2]
	case n > 3:
		names += fmt.Sprintf(", %s and %d more", e.Missing[1], n-2)
	}
	return str.UpperFirst(names) + " couldn't sync. " + again + " be tried again at the next sync."
}

// ErrRelink is a provider refusing the connection's refresh token.
var ErrRelink = errors.New("connections: the provider refused the saved sign-in")

// Where linking may send the person back: the Connections page, or the
// Android app, which starts linking in a Custom Tab. Nothing else, so
// linking is never an open redirect.
const (
	WebReturnTo = "/account/connections"
	AppReturnTo = "dev.dvjn.vitals:/connections"
)

// CallbackURL is where a provider sends the person back after linking.
func CallbackURL(ctx context.Context, provider string) string {
	return config.From(ctx).App.URL + "/connections/" + provider + "/callback"
}

// WithHTTPClient sets the client OAuth requests go through: one that never
// follows a redirect, which could send the client secret or a code elsewhere.
func WithHTTPClient(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	})
}

// Link keeps the tokens of a person's account at a provider on their
// connection to it, made new or replacing what it held. Linking another
// account at the provider starts its sync over.
func Link(ctx context.Context, userID int64, p Provider, token *oauth2.Token, providerUserID, status string) (*models.Connection, error) {
	values := db.Values{
		"access_token":     token.AccessToken,
		"token_expires_at": expiry(token),
		"scopes":           grantedScopes(token, p.OAuth(ctx)),
		"status":           status,
		"last_error":       nil,
	}
	if token.RefreshToken != "" {
		values["refresh_token"] = token.RefreshToken
	}
	var linked *string
	if providerUserID != "" {
		linked = &providerUserID
		values["provider_user_id"] = providerUserID
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (*models.Connection, error) {
		conn, err := model.Query[models.Connection]().
			WhereEq("user_id", userID).WhereEq("provider", p.ID()).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			conn = models.Connection{
				UserID: userID, Provider: p.ID(), ProviderUserID: linked,
				AccessToken: crypt.NewEncrypted(token.AccessToken), TokenExpiresAt: expiry(token),
				Scopes: values["scopes"].(string), Status: status,
				Cursors: db.NewJSON(map[string]json.RawMessage{}),
			}
			if token.RefreshToken != "" {
				conn.RefreshToken = new(crypt.NewEncrypted(token.RefreshToken))
			}
			return &conn, model.Create(ctx, &conn)
		}
		if err != nil {
			return nil, err
		}
		if linked != nil && conn.ProviderUserID != nil && *conn.ProviderUserID != *linked {
			values["cursors"] = db.NewJSON(map[string]json.RawMessage{})
			values["last_sync_at"] = nil
		}
		return &conn, model.Update(ctx, &conn, values)
	})
}

func expiry(token *oauth2.Token) *time.Time {
	if token.Expiry.IsZero() {
		return nil
	}
	return new(token.Expiry.UTC())
}

// grantedScopes is the scopes the provider says it granted, else those asked
// for.
func grantedScopes(token *oauth2.Token, config *oauth2.Config) string {
	if granted, _ := token.Extra("scope").(string); granted != "" {
		return granted
	}
	if config == nil {
		return ""
	}
	return strings.Join(config.Scopes, " ")
}

// Disconnect revokes the connection's access at the provider, as far as it
// can, and deletes the connection with its tokens. The records it synced
// stay.
func Disconnect(ctx context.Context, p Provider, conn *models.Connection) error {
	token := conn.AccessToken.Value
	if conn.RefreshToken != nil {
		// Revoking the refresh token revokes the access tokens issued with it.
		token = conn.RefreshToken.Value
	}
	if p != nil && p.OAuth(ctx) != nil {
		// A provider that can't be reached, or no longer knows the token,
		// leaves nothing more to do than forget it.
		_ = p.Revoke(ctx, token)
	}
	return model.Delete(ctx, conn)
}

// Tokens hands out a connection's access token, refreshing it when it's
// about to expire, and keeps what a refresh returns.
type Tokens struct {
	conn   *models.Connection
	config *oauth2.Config
}

func NewTokens(conn *models.Connection, config *oauth2.Config) *Tokens {
	return &Tokens{conn: conn, config: config}
}

// Access is an access token that holds for at least another minute.
func (t *Tokens) Access(ctx context.Context) (string, error) {
	if exp := t.conn.TokenExpiresAt; exp == nil || date.Now(ctx).Add(time.Minute).Before(*exp) {
		return t.conn.AccessToken.Value, nil
	}
	return t.Refresh(ctx)
}

// Refresh trades the refresh token for a new access token, or returns
// ErrRelink when the provider refuses it.
func (t *Tokens) Refresh(ctx context.Context) (string, error) {
	if t.conn.RefreshToken == nil {
		return "", ErrRelink
	}
	stale := &oauth2.Token{RefreshToken: t.conn.RefreshToken.Value, Expiry: time.Unix(1, 0)}
	token, err := t.config.TokenSource(WithHTTPClient(ctx), stale).Token()
	if retrieve, ok := errors.AsType[*oauth2.RetrieveError](err); ok && retrieve.ErrorCode == "invalid_grant" {
		return "", ErrRelink
	}
	if err != nil {
		return "", err
	}
	values := db.Values{"access_token": token.AccessToken, "token_expires_at": expiry(token)}
	if token.RefreshToken != "" && token.RefreshToken != stale.RefreshToken {
		values["refresh_token"] = token.RefreshToken
	}
	if err := model.Update(ctx, t.conn, values); err != nil {
		return "", err
	}
	return token.AccessToken, nil
}

// Run is one sync of a connection: its tokens, where each data type's sync
// has got to, and when to stop.
type Run struct {
	Connection *models.Connection
	Tokens     *Tokens
	// Deadline is when the run stops reading history and leaves the rest
	// to the next.
	Deadline time.Time
}

// Cursor reads where the data type's sync has got to into into, and says
// whether it had got anywhere.
func (r *Run) Cursor(dataType string, into any) (bool, error) {
	raw, ok := r.Connection.Cursors.V[dataType]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(raw, into)
}

// SaveCursor keeps where the data type's sync has got to, at once, so a run
// cut short goes on from there.
func (r *Run) SaveCursor(ctx context.Context, dataType string, cursor any) error {
	raw, err := json.Marshal(cursor)
	if err != nil {
		return err
	}
	if _, err := db.Exec(ctx,
		"update connections set cursors = cursors || jsonb_build_object(?::text, ?::jsonb), updated_at = ? where id = ?",
		dataType, string(raw), date.Now(ctx), r.Connection.ID); err != nil {
		return err
	}
	if r.Connection.Cursors.V == nil {
		r.Connection.Cursors.V = map[string]json.RawMessage{}
	}
	r.Connection.Cursors.V[dataType] = raw
	return nil
}

// Store keeps records in the raw store under the connection's person and
// provider.
func (r *Run) Store(ctx context.Context, records []actions.RawInput) (actions.RawResult, error) {
	return actions.StoreRawRecords(ctx, r.Connection.UserID, r.Connection.Provider, records)
}

// A run holds its connection by renewing its claim (sync_started_at) every
// claimBeat. A claim older than staleClaim is left from a worker that was
// killed, and another run may take it: by then the worker's job is about to
// run again, as its own reservation lapses after queue.Lease.
const (
	runTime    = 10 * time.Minute
	claimBeat  = queue.Heartbeat
	staleClaim = queue.Lease - claimBeat
)

// hold renews the run's claim on the connection until release is called.
func hold(ctx context.Context, connectionID int64) (release func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		beat := time.NewTicker(claimBeat)
		defer beat.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-beat.C:
				_, err := db.Exec(ctx, "update connections set sync_started_at = ? where id = ?", date.Now(ctx), connectionID)
				if err != nil && ctx.Err() == nil {
					slog.WarnContext(ctx, "a connection's claim couldn't be renewed", "connection", connectionID, "error", err)
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// Syncing is whether a run holds the connection.
func Syncing(ctx context.Context, conn *models.Connection) bool {
	return conn.SyncStartedAt != nil && date.Now(ctx).Sub(*conn.SyncStartedAt) < staleClaim
}

// Sync runs one sync of a connection when no other run holds it, and records
// how it went on the connection. It says whether data remains for another
// run. A connection whose account wasn't linked at the provider checks
// again first; one whose tokens the provider refused waits to be connected
// again.
func Sync(ctx context.Context, p Provider, connectionID int64) (more bool, err error) {
	now := date.Now(ctx)
	// Laravel runs a statement again when the connection drops before its
	// answer, but not in a transaction. The second time, the claim would look
	// like another run's.
	claimed, err := db.TransactionValue(ctx, func(ctx context.Context) (sql.Result, error) {
		return db.Exec(ctx, `
			update connections set sync_started_at = ?
			where id = ? and status <> ? and (sync_started_at is null or sync_started_at < ?)`,
			now, connectionID, models.ConnectionRelink, now.Add(-staleClaim))
	})
	if err != nil {
		return false, err
	}
	if n, err := claimed.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	conn, err := model.Find[models.Connection](ctx, connectionID)
	if err != nil {
		return false, err
	}
	config := p.OAuth(ctx)
	if config == nil {
		return false, finish(ctx, &conn, db.Values{"last_error": p.Name() + " isn't configured on this server."})
	}

	tokens := NewTokens(&conn, config)
	if conn.Status == models.ConnectionNotLinked {
		id, err := p.Identify(ctx, tokens)
		if err != nil {
			slog.WarnContext(ctx, "connection identity check failed", "connection", connectionID, "provider", p.ID(), "error", err)
			return false, finish(ctx, &conn, failure(p, err))
		}
		if err := model.Update(ctx, &conn, db.Values{"status": models.ConnectionConnected, "provider_user_id": id}); err != nil {
			return false, err
		}
	}

	run := &Run{Connection: &conn, Tokens: tokens, Deadline: now.Add(runTime)}
	release := hold(ctx, connectionID)
	defer release()
	more, err = p.Sync(ctx, run)
	release()
	if errors.Is(err, ErrStopped) {
		return true, finish(ctx, &conn, db.Values{})
	}
	if incomplete, ok := errors.AsType[*Incomplete](err); ok {
		return more, finish(ctx, &conn, db.Values{"last_sync_at": date.Now(ctx), "last_error": incomplete.message()})
	}
	if err != nil {
		slog.WarnContext(ctx, "connection sync failed", "connection", connectionID, "provider", p.ID(), "error", err)
		return false, finish(ctx, &conn, failure(p, err))
	}
	return more, finish(ctx, &conn, db.Values{"last_sync_at": date.Now(ctx), "last_error": nil})
}

// finish records a run's outcome and lets the next run take the connection.
func finish(ctx context.Context, conn *models.Connection, values db.Values) error {
	values["sync_started_at"] = nil
	return model.Update(ctx, conn, values)
}

// NotEnabled is ErrNotEnabled in words for the person.
func NotEnabled(p Provider) string {
	return "The " + p.Name() + " API isn't enabled in this server's Google Cloud project. Once whoever runs the server enables it there, Sync Now."
}

// failure is what a failed run leaves on its connection: a status for an
// account the provider won't serve, and in every case what went wrong in
// words for the person; the log has the error itself.
func failure(p Provider, err error) db.Values {
	switch {
	case errors.Is(err, ErrNotLinked):
		return db.Values{
			"status":     models.ConnectionNotLinked,
			"last_error": "The account isn't linked to " + p.Name() + " yet. Sign in to the " + p.Name() + " app with it, then Sync Now.",
		}
	case errors.Is(err, ErrRelink):
		return db.Values{
			"status":     models.ConnectionRelink,
			"last_error": p.Name() + " no longer accepts this connection's sign-in. Connect again.",
		}
	}
	if errors.Is(err, ErrNotEnabled) {
		return db.Values{"last_error": NotEnabled(p)}
	}
	return db.Values{"last_error": p.Name() + " couldn't sync. It'll be tried again within 3 hours, or use Sync Now."}
}
