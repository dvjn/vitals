package services

import (
	"cmp"
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	OIDC OIDC
	// PasswordSignIn is AUTH_PASSWORDS, nil when unset; the setting as it
	// stands is actions.PasswordSignIn.
	PasswordSignIn *bool
	GoogleHealth   GoogleHealth
}

// GoogleHealth is the OAuth client and endpoints of the Google Health API
// connection. It's offered only with a client ID and secret. The endpoints
// are Google's unless the environment points them elsewhere, as at a local
// stand-in.
type GoogleHealth struct {
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	RevokeURL    string
	APIURL       string
	// Pace is the least time between one connection's API requests, and
	// Backoff the first wait after a 429 or 503, doubled on each retry.
	Pace    time.Duration
	Backoff time.Duration
}

// OIDC is what the environment sets of the instance's SSO provider. A setting
// left out here comes from the instance's settings; the provider as it stands
// is actions.InstanceSSO.
type OIDC struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURI is APP_URL's callback unless set.
	RedirectURI string
	// AutoProvision is nil when unset.
	AutoProvision *bool
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		OIDC: OIDC{
			Issuer:        env.String("OIDC_ISSUER"),
			ClientID:      env.String("OIDC_CLIENT_ID"),
			ClientSecret:  env.String("OIDC_CLIENT_SECRET"),
			RedirectURI:   env.String("OIDC_REDIRECT_URI"),
			AutoProvision: optionalBool(env, "OIDC_AUTO_PROVISION"),
		},
		PasswordSignIn: optionalBool(env, "AUTH_PASSWORDS"),
		GoogleHealth: GoogleHealth{
			ClientID:     env.String("GOOGLE_HEALTH_CLIENT_ID"),
			ClientSecret: env.String("GOOGLE_HEALTH_CLIENT_SECRET"),
			AuthURL:      cmp.Or(env.String("GOOGLE_HEALTH_AUTH_URL"), "https://accounts.google.com/o/oauth2/v2/auth"),
			TokenURL:     cmp.Or(env.String("GOOGLE_HEALTH_TOKEN_URL"), "https://oauth2.googleapis.com/token"),
			RevokeURL:    cmp.Or(env.String("GOOGLE_HEALTH_REVOKE_URL"), "https://oauth2.googleapis.com/revoke"),
			APIURL:       cmp.Or(env.String("GOOGLE_HEALTH_API_URL"), "https://health.googleapis.com"),
			// Unverified apps get 2.5 requests a second per person.
			Pace:    400 * time.Millisecond,
			Backoff: time.Second,
		},
	}
}

func optionalBool(env *config.Env, name string) *bool {
	if _, set := env.Lookup(name); !set {
		return nil
	}

	return new(env.Bool(name))
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
