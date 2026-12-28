package adminsigninprovider

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Provider struct {
	Issuer       string `json:"issuer"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

func (f *Provider) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Issuer, rule.URL, rule.Max(255)),
		rule.Field(&f.ClientID, rule.Max(255)),
	)
}

// Update saves the OIDC provider's settings that the environment
// doesn't set. A blank secret keeps the one saved before.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	sso, err := actions.LoadInstanceSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	editable := func(setting string) bool { return sso.Locked[setting] == "" }
	if !editable("issuer") && !editable("client_id") && !editable("client_secret") {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[Provider]()
	if err != nil {
		return web.Fail(err)
	}

	var invalid validation.Errors
	if editable("issuer") && form.Issuer == "" {
		invalid.Add("issuer", "The issuer URL field is required.")
	}
	if editable("client_id") && form.ClientID == "" {
		invalid.Add("client_id", "The client ID field is required.")
	}
	if editable("client_secret") && form.ClientSecret == "" && sso.ClientSecret == "" {
		invalid.Add("client_secret", "The client secret field is required.")
	}
	if len(invalid) > 0 {
		return web.InvalidErrors(invalid)
	}

	settings := map[string]string{"issuer": form.Issuer, "client_id": form.ClientID}
	if form.ClientSecret != "" {
		settings["client_secret"] = form.ClientSecret
	}
	for setting := range settings {
		if !editable(setting) {
			delete(settings, setting)
		}
	}
	if err := actions.SaveInstanceSSO(r, settings); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

// Destroy removes the saved provider, leaving what the environment sets. It
// refuses while password sign-in is set off, since nobody could then sign in
// the way the setting says.
func Destroy(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	passwords, err := actions.LoadPasswordSignIn(r)
	if err != nil {
		return web.Fail(err)
	}
	if !passwords.Setting {
		return web.Invalid("provider", "Password sign-in is off. Turn it on before removing the provider.")
	}
	if err := actions.ForgetInstanceSSO(r); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
