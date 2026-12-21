package adminsigninpasswords

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Setting struct {
	On bool `json:"on"`
}

// Update turns password sign-in on or off. It goes off only while the
// OIDC provider is configured, so someone can still sign in.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	passwords, err := actions.LoadPasswordSignIn(r)
	if err != nil {
		return web.Fail(err)
	}
	if passwords.LockedBy != "" {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[Setting]()
	if err != nil {
		return web.Fail(err)
	}
	if !form.On && !passwords.SSO {
		return web.Invalid("on", "Set up OIDC before turning passwords off.")
	}
	if err := actions.SavePasswordSignIn(r, form.On); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
