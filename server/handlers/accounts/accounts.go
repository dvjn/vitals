package accounts

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type FirstAccount struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *FirstAccount) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

// Store makes the first account, an instance admin, and signs it in. With SSO
// configured the first account comes from SSO instead. Later accounts come
// from admins or SSO.
func Store(r *web.Request) *web.Response {
	first, err := actions.FirstAccount(r)
	if err != nil {
		return web.Fail(err)
	}
	if !first {
		return web.Abort(http.StatusNotFound)
	}
	sso, err := actions.LoadInstanceSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	if sso.Configured() {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[FirstAccount]()
	if err != nil {
		return web.Fail(err)
	}
	user, err := actions.CreateUser(r, form.Name, form.Email, form.Password, true)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/")
}
