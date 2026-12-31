package oauth

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// Register adds a client with its name and redirect URIs, which the caller
// has checked, and gives it a new client ID.
func Register(ctx context.Context, name string, redirectURIs []string) (models.OAuthClient, error) {
	client := models.OAuthClient{
		ClientID:     rand32(),
		Name:         name,
		RedirectURIs: db.JSON[[]string]{V: redirectURIs},
	}
	return client, model.Create(ctx, &client)
}

// FindClient is the client with the client ID, or nil.
func FindClient(ctx context.Context, clientID string) (*models.OAuthClient, error) {
	if clientID == "" {
		return nil, nil
	}
	client, err := model.Query[models.OAuthClient]().WhereEq("client_id", clientID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	return &client, err
}

// Approved reports whether the person has approved the client for every one
// of the scopes.
func Approved(ctx context.Context, userID int64, client *models.OAuthClient, scopes []string) (bool, error) {
	grant, err := model.Query[models.OAuthGrant]().
		WhereEq("user_id", userID).WhereEq("oauth_client_id", client.ID).First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return Covers(strings.Fields(grant.Scopes), scopes), nil
}

// Authorize records the person's approval of the client for the scopes,
// added to any they approved before, and issues a code for them that the
// client trades for tokens at the redirect URI with the PKCE verifier of the
// challenge.
func Authorize(ctx context.Context, userID int64, client *models.OAuthClient, scopes []string, redirectURI, challenge string) (string, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (string, error) {
		now := date.Now(ctx)
		grant, err := db.SelectOne[struct {
			ID     int64
			Scopes string
		}](ctx, `
			insert into oauth_grants (user_id, oauth_client_id, scopes, created_at, updated_at)
			values (?, ?, ?, ?, ?)
			on conflict (user_id, oauth_client_id) do update set updated_at = excluded.updated_at
			returning id, scopes`,
			userID, client.ID, strings.Join(scopes, " "), now, now)
		if err != nil {
			return "", err
		}
		all := Union(strings.Fields(grant.Scopes), scopes)
		if _, err := db.Exec(ctx, `update oauth_grants set scopes = ? where id = ?`, strings.Join(all, " "), grant.ID); err != nil {
			return "", err
		}

		code := secret()
		_, err = db.Exec(ctx, `
			insert into oauth_codes (code_hash, oauth_grant_id, scopes, redirect_uri, code_challenge, expires_at, created_at)
			values (?, ?, ?, ?, ?, ?, ?)`,
			hashOf(code), grant.ID, strings.Join(scopes, " "), redirectURI, challenge, now.Add(CodeTTL), now)
		return code, err
	})
}

// Tokens is what the token endpoint answers a grant with.
type Tokens struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// Exchange trades a code for tokens. A code works once, before it expires,
// for the client and redirect URI it was issued to, with the verifier of
// its challenge.
func Exchange(ctx context.Context, client *models.OAuthClient, code, redirectURI, verifier string) (*Tokens, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*Tokens, error) {
		issued, err := db.SelectOne[struct {
			OAuthGrantID  int64 `db:"oauth_grant_id"`
			Scopes        string
			RedirectURI   string
			CodeChallenge string
			ExpiresAt     time.Time
		}](ctx, `
			delete from oauth_codes c using oauth_grants g
			where c.code_hash = ? and g.id = c.oauth_grant_id and g.oauth_client_id = ?
			returning c.oauth_grant_id, c.scopes, c.redirect_uri, c.code_challenge, c.expires_at`,
			hashOf(code), client.ID)
		switch {
		case db.IsNotFound(err):
			return nil, invalidGrant("The code is unknown or was used.")
		case err != nil:
			return nil, err
		case !issued.ExpiresAt.After(date.Now(ctx)):
			return nil, invalidGrant("The code expired.")
		case issued.RedirectURI != redirectURI:
			return nil, invalidGrant("The redirect URI isn't the one the code was issued to.")
		case !verifies(verifier, issued.CodeChallenge):
			return nil, invalidGrant("The code verifier doesn't match the code challenge.")
		}
		return issue(ctx, issued.OAuthGrantID, rand32(), strings.Fields(issued.Scopes))
	})
}

// Refresh trades a refresh token for new tokens of the same or fewer scopes.
//
// Each refresh token is traded once. One that was traded before is taken
// again while no token issued since has been used, which is how it looks when
// the answer never reached the client; the unused access token stops working.
// Once a later token has been used, two parties hold the family, and every
// token issued since the code it descends from is revoked.
func Refresh(ctx context.Context, client *models.OAuthClient, refreshToken, scope string) (*Tokens, error) {
	var reused string
	var grantID int64
	tokens, err := db.TransactionValue(ctx, func(ctx context.Context) (*Tokens, error) {
		held, err := db.SelectOne[struct {
			ID           int64
			OAuthGrantID int64 `db:"oauth_grant_id"`
			Family       string
			Scopes       string
			ExpiresAt    time.Time
		}](ctx, `
			select t.id, t.oauth_grant_id, t.family, t.scopes, t.expires_at
			from oauth_tokens t join oauth_grants g on g.id = t.oauth_grant_id
			where t.token_hash = ? and t.kind = 'refresh' and g.oauth_client_id = ?
			for update of t`,
			hashOf(refreshToken), client.ID)
		switch {
		case db.IsNotFound(err):
			return nil, invalidGrant("The refresh token is unknown or revoked.")
		case err != nil:
			return nil, err
		}
		// IDs only rise within a family. Locked in their order, as Verify
		// does, so a first use and a retry can't both go through.
		later, err := db.Select[struct{ Used bool }](ctx, `
			select (used_at is not null or received_at is not null) as used
			from oauth_tokens where family = ? and id > ?
			order by id for update`,
			held.Family, held.ID)
		if err != nil {
			return nil, err
		}
		switch {
		case slices.ContainsFunc(later, func(t struct{ Used bool }) bool { return t.Used }):
			reused, grantID = held.Family, held.OAuthGrantID
			return nil, invalidGrant("The refresh token was used before; its tokens are revoked.")
		case !held.ExpiresAt.After(date.Now(ctx)):
			return nil, invalidGrant("The refresh token expired.")
		}

		scopes := strings.Fields(held.Scopes)
		if scope != "" {
			asked, err := ParseScopes(scope)
			if err != nil {
				return nil, err
			}
			if !Covers(scopes, asked) {
				return nil, &Error{Code: "invalid_scope", Description: "A refresh can't add scopes."}
			}
			scopes = asked
		}
		if _, err := db.Exec(ctx, `update oauth_tokens set used_at = ? where id = ?`, date.Now(ctx), held.ID); err != nil {
			return nil, err
		}
		if len(later) > 0 {
			if _, err := db.Exec(ctx, `delete from oauth_tokens where family = ? and kind = 'access' and id > ?`, held.Family, held.ID); err != nil {
				return nil, err
			}
		}
		return issue(ctx, held.OAuthGrantID, held.Family, scopes)
	})
	if reused != "" {
		// Outside the transaction, which the error rolls back.
		if _, err := db.Exec(ctx, `delete from oauth_tokens where family = ?`, reused); err != nil {
			return nil, err
		}
		slog.WarnContext(ctx, "OAuth tokens revoked, as a refresh token was used again",
			"client", client.Name, "client_id", client.ClientID, "grant", grantID)
	}
	return tokens, err
}

// issue makes an access token and a refresh token under the grant, in that
// order, which receive relies on.
func issue(ctx context.Context, grantID int64, family string, scopes []string) (*Tokens, error) {
	now := date.Now(ctx)
	tokens := &Tokens{
		AccessToken:  "vat_" + secret(),
		TokenType:    "Bearer",
		ExpiresIn:    int(AccessTTL.Seconds()),
		RefreshToken: "vrt_" + secret(),
		Scope:        strings.Join(scopes, " "),
	}
	_, err := db.Exec(ctx, `
		insert into oauth_tokens (token_hash, oauth_grant_id, kind, family, scopes, expires_at, created_at)
		values (?, ?, 'access', ?, ?, ?, ?), (?, ?, 'refresh', ?, ?, ?, ?)`,
		hashOf(tokens.AccessToken), grantID, family, tokens.Scope, now.Add(AccessTTL), now,
		hashOf(tokens.RefreshToken), grantID, family, tokens.Scope, now.Add(RefreshTTL), now)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(ctx, `update oauth_grants set last_used_at = ? where id = ?`, now, grantID)
	return tokens, err
}

// Revoke revokes a token the client holds, and every token issued with it
// since the code they descend from (RFC 7009). An unknown token is already
// revoked.
func Revoke(ctx context.Context, client *models.OAuthClient, token string) error {
	_, err := db.Exec(ctx, `
		delete from oauth_tokens where family in (
			select t.family from oauth_tokens t join oauth_grants g on g.id = t.oauth_grant_id
			where t.token_hash = ? and g.oauth_client_id = ?
		)`, hashOf(token), client.ID)
	return err
}

// Access is what an access token lets its bearer do, and for whom.
type Access struct {
	UserID int64
	// ClientID is the app's key in oauth_clients.
	ClientID int64
	Scopes   []string
}

// ErrInvalidToken is an access token that's unknown, revoked or expired.
var ErrInvalidToken = errors.New("oauth: invalid access token")

// Verify reads an access token. It notes the token's first use, and when the
// grant was last used, at most once a minute.
func Verify(ctx context.Context, token string) (*Access, error) {
	held, err := db.SelectOne[struct {
		ID            int64
		Family        string
		ReceivedAt    *time.Time
		OAuthGrantID  int64 `db:"oauth_grant_id"`
		OAuthClientID int64 `db:"oauth_client_id"`
		UserID        int64
		Scopes        string
		ExpiresAt     time.Time
		LastUsedAt    *time.Time
	}](ctx, `
		select t.id, t.family, t.received_at, t.oauth_grant_id, g.oauth_client_id, g.user_id, t.scopes, t.expires_at, g.last_used_at
		from oauth_tokens t join oauth_grants g on g.id = t.oauth_grant_id
		where t.token_hash = ? and t.kind = 'access'`, hashOf(token))
	if db.IsNotFound(err) {
		return nil, ErrInvalidToken
	}
	if err != nil {
		return nil, err
	}
	now := date.Now(ctx)
	if !held.ExpiresAt.After(now) {
		return nil, ErrInvalidToken
	}
	if held.ReceivedAt == nil {
		if err := receive(ctx, held.ID, held.Family); err != nil {
			return nil, err
		}
	}
	if held.LastUsedAt == nil || now.Sub(*held.LastUsedAt) > time.Minute {
		if _, err := db.Exec(ctx, `update oauth_grants set last_used_at = ? where id = ?`, now, held.OAuthGrantID); err != nil {
			return nil, err
		}
	}
	return &Access{UserID: held.UserID, ClientID: held.OAuthClientID, Scopes: strings.Fields(held.Scopes)}, nil
}

// receive notes that the client holds the access token and the refresh token
// issued with it. A token replaced in the meantime is invalid.
func receive(ctx context.Context, accessID int64, family string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		_, err := db.SelectOne[int64](ctx, `update oauth_tokens set received_at = ? where id = ? returning id`, now, accessID)
		if db.IsNotFound(err) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, `
			update oauth_tokens set received_at = ? where id = (
				select min(id) from oauth_tokens where family = ? and kind = 'refresh' and id > ?
			)`, now, family, accessID)
		return err
	})
}

// PruneExpired deletes codes and tokens that can no longer be used.
func PruneExpired(ctx context.Context) error {
	now := date.Now(ctx)
	if _, err := db.Exec(ctx, `delete from oauth_codes where expires_at < ?`, now); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `delete from oauth_tokens where expires_at < ?`, now)
	return err
}
