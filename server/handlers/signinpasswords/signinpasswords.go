package signinpasswords

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/signinemails"
)

// Create shows the second step of signing in, the password, for the email
// the first step took.
func Create(r *web.Request) *web.Response {
	email, ok := r.Session().Value[string](signinemails.SessionKey)
	if !ok || email == "" {
		return web.RedirectRoute("login")
	}
	return inertia.Render("SignIn", inertia.Props{
		"setup": false,
		"step":  "password",
		"email": email,
	})
}
