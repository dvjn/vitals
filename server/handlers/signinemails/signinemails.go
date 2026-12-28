package signinemails

import (
	"database/sql"
	"errors"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// SessionKey holds the email the password step is for.
const SessionKey = "sign_in_email"

type Email struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *Email) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)))
}

// Store takes the first step of signing in, the email, and picks the next:
// the provider when passwords are off or the account has none, else the
// password. An unknown email gets the same next step as an account with a
// password, so the answer doesn't tell whether one exists.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Email]()
	if err != nil {
		return web.Fail(err)
	}
	passwords, err := actions.LoadPasswordSignIn(r)
	if err != nil {
		return web.Fail(err)
	}

	toProvider := !passwords.On()
	if !toProvider && passwords.SSO {
		user, err := model.Query[models.User]().WhereEq("email", form.Email).First(r)
		switch {
		case err == nil:
			toProvider = user.Password == nil
		case !errors.Is(err, sql.ErrNoRows):
			return web.Fail(err)
		}
	}
	if toProvider {
		return inertia.Location("/auth/oidc?" + url.Values{"login_hint": {form.Email}}.Encode())
	}

	r.Session().Put(SessionKey, form.Email)
	return web.Redirect("/login/password")
}
