package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	OIDC OIDC
	// PasswordSignIn is AUTH_PASSWORDS, nil when unset; the setting as it
	// stands is actions.PasswordSignIn.
	PasswordSignIn *bool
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
