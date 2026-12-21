package adminsigninnewaccounts

import (
	"net/http"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Setting struct {
	On bool `json:"on"`
}

// Update sets whether someone the OIDC provider signs in gets an
// account when no account uses their verified email. It needs a configured
// provider, since only OIDC sign-in makes accounts this way.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	sso, err := actions.LoadInstanceSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	if sso.Locked["auto_provision"] != "" {
		return web.Abort(http.StatusForbidden)
	}
	if !sso.Configured() {
		return web.Invalid("new_accounts", "Set up OIDC first.")
	}
	form, err := r.Validate[Setting]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SaveInstanceSSO(r, map[string]string{"auto_provision": strconv.FormatBool(form.On)}); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
