package sessions

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/signinemails"
	"app/models"
)

// Create shows the first step of signing in, the email, or on an instance
// without accounts the form that makes the first.
func Create(r *web.Request) *web.Response {
	first, err := actions.FirstAccount(r)
	if err != nil {
		return web.Fail(err)
	}
	sso, err := actions.LoadInstanceSSO(r)
	if err != nil {
		return web.Fail(err)
	}

	email, _ := r.Session().Value[string](signinemails.SessionKey)

	return inertia.Render("SignIn", inertia.Props{
		"setup": first,
		"step":  "email",
		"email": email,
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
// minute for each address and client. It refuses while password sign-in is
// off.
func Store(r *web.Request) *web.Response {
	passwords, err := actions.LoadPasswordSignIn(r)
	if err != nil {
		return web.Fail(err)
	}
	if !passwords.On() {
		return web.Abort(http.StatusForbidden)
	}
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
	r.Session().Forget(signinemails.SessionKey)

	return auth.RedirectIntended("/")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)

	return web.RedirectRoute("login")
}
