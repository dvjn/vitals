package adminsignin

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Edit shows how people sign in to the instance: its OIDC provider,
// without the secret, whether passwords sign people in, and whether OIDC
// sign-in makes new accounts, with which of these the
// environment sets.
func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	sso, err := actions.LoadInstanceSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	passwords, err := actions.LoadPasswordSignIn(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/SignIn", inertia.Props{
		"password_sign_in": map[string]any{
			"on":     passwords.On(),
			"locked": passwords.LockedBy,
		},
		"sso": map[string]any{
			"issuer":         sso.Issuer,
			"client_id":      sso.ClientID,
			"secret_set":     sso.ClientSecret != "",
			"redirect_uri":   sso.RedirectURI,
			"auto_provision": sso.AutoProvision,
			"locked":         sso.Locked,
			"read_only":      sso.ReadOnly(),
			"configured":     sso.Configured(),
			"stored":         sso.Stored,
		},
	})
}
