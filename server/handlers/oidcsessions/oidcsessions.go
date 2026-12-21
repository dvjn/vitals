package oidcsessions

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"golang.org/x/oauth2"

	"app/actions"
	"app/models"
)

const pendingLoginKey = "oidc_pending"

const loginLifetime = 10 * time.Minute

type pendingLogin struct {
	State     string    `json:"state"`
	Nonce     string    `json:"nonce"`
	Verifier  string    `json:"verifier"`
	StartedAt time.Time `json:"started_at"`
}

type claims struct {
	Name          string `json:"name"`
	Email         string `json:"email"`
	EmailVerified *bool  `json:"email_verified"`
}

// Create starts signing in through the instance's provider, passing on a
// login_hint.
func Create(r *web.Request) *web.Response {
	sso, err := configured(r)
	if err != nil {
		return web.Fail(err)
	}
	if sso == nil {
		return web.Abort(http.StatusNotFound)
	}

	ctx := withHTTPClient(r)
	_, client, err := discover(ctx, sso)
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusBadGateway, Err: err})
	}

	login := pendingLogin{
		State:     rand.Text(),
		Nonce:     rand.Text(),
		Verifier:  oauth2.GenerateVerifier(),
		StartedAt: date.Now(r),
	}
	r.Session().Put(pendingLoginKey, login)

	options := []oauth2.AuthCodeOption{oidc.Nonce(login.Nonce), oauth2.S256ChallengeOption(login.Verifier)}
	// The email from the sign-in page, so the provider can skip asking for it.
	if hint := r.URL.Query().Get("login_hint"); hint != "" {
		options = append(options, oauth2.SetAuthURLParam("login_hint", hint))
	}
	return web.Redirect(client.AuthCodeURL(login.State, options...))
}

// Store is the provider's callback: it checks the sign-in this session
// started, and signs in the account the identity belongs to.
func Store(r *web.Request) *web.Response {
	sso, err := configured(r)
	if err != nil {
		return web.Fail(err)
	}
	if sso == nil {
		return web.Abort(http.StatusNotFound)
	}
	pending, ok := r.Session().Value[pendingLogin](pendingLoginKey)
	query := r.URL.Query()
	if !ok || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(pending.State)) != 1 {
		return web.Abort(http.StatusBadRequest)
	}
	r.Session().Forget(pendingLoginKey)

	age := date.Now(r).Sub(pending.StartedAt)
	if age < 0 || age >= loginLifetime || query.Has("error") || query.Get("code") == "" {
		return web.Abort(http.StatusBadRequest)
	}

	ctx := withHTTPClient(r)
	provider, client, err := discover(ctx, sso)
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusBadGateway, Err: err})
	}
	token, err := client.Exchange(ctx, query.Get("code"), oauth2.VerifierOption(pending.Verifier))
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusBadGateway, Err: err})
	}

	rawIDToken, _ := token.Extra("id_token").(string)
	idToken, err := provider.Verifier(&oidc.Config{ClientID: sso.ClientID, Now: func() time.Time { return date.Now(r) }}).Verify(ctx, rawIDToken)
	if err != nil || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(pending.Nonce)) != 1 {
		return web.Abort(http.StatusUnauthorized)
	}
	var profile claims
	if err := idToken.Claims(&profile); err != nil {
		return web.Abort(http.StatusUnauthorized)
	}

	user, err := findOrProvision(r, sso, idToken.Issuer, idToken.Subject, profile)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}
	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntended("/")
}

// configured is the instance's provider, or nil while it lacks a setting.
func configured(ctx context.Context) (*actions.InstanceSSO, error) {
	sso, err := actions.LoadInstanceSSO(ctx)
	if err != nil || !sso.Configured() {
		return nil, err
	}
	return sso, nil
}

func discover(ctx context.Context, sso *actions.InstanceSSO) (*oidc.Provider, *oauth2.Config, error) {
	provider, err := oidc.NewProvider(ctx, sso.Issuer)
	if err != nil {
		return nil, nil, err
	}

	return provider, &oauth2.Config{
		ClientID:     sso.ClientID,
		ClientSecret: sso.ClientSecret,
		RedirectURL:  sso.RedirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
	}, nil
}

// The provider's endpoints must not redirect: following one could send the
// client secret or authorization code somewhere other than the issuer.
func withHTTPClient(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	})
}

// findOrProvision returns the account the identity signs in to, or nil when
// it has none and may not get one.
//
// An identity seen before signs in to its account. A new one with a verified
// email is linked to the account that uses the email, or, with
// auto-provisioning on or on an instance without accounts, to a new account.
func findOrProvision(ctx context.Context, sso *actions.InstanceSSO, issuer, subject string, profile claims) (*models.User, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*models.User, error) {
		user, err := model.Query[models.User]().
			WhereRaw("exists (select 1 from user_identities i where i.user_id = users.id and i.issuer = ? and i.subject = ?)", issuer, subject).
			First(ctx)
		if err == nil {
			return &user, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}

		email := strings.ToLower(profile.Email)
		if profile.EmailVerified == nil || !*profile.EmailVerified || email == "" {
			return nil, nil
		}
		first, err := actions.FirstAccount(ctx)
		if err != nil {
			return nil, err
		}
		user, err = model.Query[models.User]().WhereEq("email", email).First(ctx)
		switch {
		case errors.Is(err, sql.ErrNoRows) && (sso.AutoProvision || first):
			created, err := actions.CreateUser(ctx, cmp.Or(profile.Name, email), email, "", false)
			if err != nil {
				return nil, err
			}
			user = *created
		case errors.Is(err, sql.ErrNoRows):
			return nil, nil
		case err != nil:
			return nil, err
		}

		if err := model.Create(ctx, &models.UserIdentity{UserID: user.ID, Issuer: issuer, Subject: subject}); err != nil {
			return nil, err
		}
		return &user, nil
	})
}
