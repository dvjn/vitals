package sessions

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Create shows the sign-in page, or on an instance without accounts the form
// that makes the first.
func Create(r *web.Request) *web.Response {
	first, err := actions.FirstAccount(r)
	if err != nil {
		return web.Fail(err)
	}
	sso, err := actions.LoadInstanceSSO(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("SignIn", inertia.Props{
		"setup": first,
		"sso":   sso.Configured(),
	})
}

type SignIn struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *SignIn) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

// Store signs in with an email and password, allowing five wrong passwords a
// minute for each address and client.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[SignIn]()
	if err != nil {
		return web.Fail(err)
	}

	limit := rate.PerMinute(5)
	key := "sign-in:" + form.Email + "|" + r.IP()
	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("password", "Too many tries. Wait :seconds seconds."))
		}
		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		if err := rate.Hit(r, key, limit); err != nil {
			return web.Fail(err)
		}
		return web.Invalid("password", "Wrong email or password.")
	}
	if err := rate.Clear(r, key); err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntended("/")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)

	return web.RedirectRoute("login")
}
