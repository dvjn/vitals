package accountpasswords

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Edit(r *web.Request) *web.Response {
	if res := passwordsOff(r); res != nil {
		return res
	}
	return inertia.Render("Account/Password", inertia.Props{
		"hasPassword": models.CurrentUser(r).Password != nil,
	})
}

type NewPassword struct {
	CurrentPassword string `json:"current_password"`
	Password        string `json:"password"`
}

func (f *NewPassword) Rules(r *web.Request) (validation.Rules, error) {
	rules := []validation.FieldRules{
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	}
	// An account that signs in through SSO may set its first password
	// without one to confirm.
	if models.CurrentUser(r).Password != nil {
		rules = append(rules, rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword))
	}
	return validation.For(f, rules...), nil
}

// Update changes the signed-in account's password, which signs it out on
// its other devices.
func Update(r *web.Request) *web.Response {
	if res := passwordsOff(r); res != nil {
		return res
	}
	form, err := r.Validate[NewPassword]()
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

// passwordsOff refuses while password sign-in is off.
func passwordsOff(r *web.Request) *web.Response {
	passwords, err := actions.LoadPasswordSignIn(r)
	if err != nil {
		return web.Fail(err)
	}
	if !passwords.On() {
		return web.Abort(http.StatusForbidden)
	}
	return nil
}
