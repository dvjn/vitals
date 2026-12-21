package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/handlers/accountpasswords"
	"app/handlers/accounts"
	"app/handlers/adminpasswordsignin"
	"app/handlers/adminsso"
	"app/handlers/adminuserpasswords"
	"app/handlers/adminusers"
	"app/handlers/home"
	"app/handlers/oidcsessions"
	"app/handlers/sessions"
	"app/handlers/signinemails"
	"app/handlers/signinpasswords"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login/email", signinemails.Store).
			Middleware(middleware.ThrottlePerMinute(30).WithBucket("sign-in-email"))
		route.Get("/login/password", signinpasswords.Create)
		route.Post("/login", sessions.Store)
		route.Post("/accounts", accounts.Store).
			Middleware(middleware.ThrottlePerMinute(5).WithBucket("first-account"))
	})
	route.Post("/logout", sessions.Destroy)

	route.Get("/auth/oidc", oidcsessions.Create).
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-start"))
	route.Get("/auth/oidc/callback", oidcsessions.Store).
		Middleware(middleware.ThrottlePerMinute(15).WithBucket("oidc-callback"))

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/", home.Show).Name("home")
		route.Get("/account", account.Edit)
		route.Patch("/account", account.Update)
		route.Get("/account/password", accountpasswords.Edit)
		route.Put("/account/password", accountpasswords.Update)
		route.Redirect("/admin", "/admin/users")
		route.Get("/admin/users", adminusers.Index)
		route.Post("/admin/users", adminusers.Store)
		route.Patch("/admin/users/{user}", adminusers.Update)
		route.Delete("/admin/users/{user}", adminusers.Destroy)
		route.Put("/admin/users/{user}/password", adminuserpasswords.Update)
		route.Get("/admin/sso", adminsso.Edit)
		route.Put("/admin/sso", adminsso.Update)
		route.Delete("/admin/sso", adminsso.Destroy)
		route.Put("/admin/sso/passwords", adminpasswordsignin.Update)
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
