package routes

import (
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/handlers/accountconnections"
	"app/handlers/accountpasswords"
	"app/handlers/accounts"
	"app/handlers/accountsignin"
	"app/handlers/adminsignin"
	"app/handlers/adminsigninnewaccounts"
	"app/handlers/adminsigninpasswords"
	"app/handlers/adminsigninprovider"
	"app/handlers/adminuserpasswords"
	"app/handlers/adminusers"
	"app/handlers/connectedapps"
	"app/handlers/connectionlinks"
	"app/handlers/connectionsyncs"
	"app/handlers/home"
	"app/handlers/imports"
	"app/handlers/oauthauthorizations"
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
		route.Get("/imports", imports.Index)
		// An archive can run to gigabytes: no size limit, and time to store it.
		route.Post("/imports", imports.Store).
			Limits(web.Limits{Uploads: web.NoLimit}).
			Timeout(30 * time.Minute)
		route.Get("/account", account.Edit)
		route.Patch("/account", account.Update)
		route.Get("/account/sign-in", accountsignin.Edit)
		route.Put("/account/sign-in/password", accountpasswords.Update)
		route.Get("/account/apps", connectedapps.Index)
		route.Delete("/account/apps/{app}", connectedapps.Destroy)
		route.Get("/account/connections", accountconnections.Index)
		route.Delete("/account/connections/{provider}", accountconnections.Destroy)
		route.Post("/account/connections/{provider}/sync", connectionsyncs.Store)
		route.Get("/connections/{provider}/link", connectionlinks.Create).
			Middleware(middleware.ThrottlePerMinute(15).WithBucket("connection-link"))
		route.Get("/connections/{provider}/callback", connectionlinks.Store).
			Middleware(middleware.ThrottlePerMinute(15).WithBucket("connection-callback"))
		route.Get("/oauth/authorize", oauthauthorizations.Create)
		route.Post("/oauth/authorize", oauthauthorizations.Store)
		route.Redirect("/admin", "/admin/users")
		route.Get("/admin/users", adminusers.Index)
		route.Post("/admin/users", adminusers.Store)
		route.Patch("/admin/users/{user}", adminusers.Update)
		route.Delete("/admin/users/{user}", adminusers.Destroy)
		route.Put("/admin/users/{user}/password", adminuserpasswords.Update)
		route.Get("/admin/sign-in", adminsignin.Edit)
		route.Put("/admin/sign-in/provider", adminsigninprovider.Update)
		route.Delete("/admin/sign-in/provider", adminsigninprovider.Destroy)
		route.Put("/admin/sign-in/passwords", adminsigninpasswords.Update)
		route.Put("/admin/sign-in/new-accounts", adminsigninnewaccounts.Update)
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
