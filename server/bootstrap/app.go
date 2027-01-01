package bootstrap

import (
	"net/http"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/actions"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:    routes.Web,
			API:    routes.API,
			Bare:   routes.OAuth,
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// TRUSTED_PROXIES lists the addresses of a TLS proxy in front of the
			// app, comma separated, so redirects keep https. The kernel is built
			// before .env reaches the process environment, so read it here...
			m.TrustedProxies = config.ReadEnv(config.Root()).List("TRUSTED_PROXIES")

			// MCP clients in a browser, such as an inspector, discover and
			// call the server and its authorization server from their origin.
			m.Replace(middleware.HandleCORS{
				Paths:          []string{"api/*", "mcp", "oauth/register", "oauth/token", "oauth/revoke", ".well-known/*"},
				ExposedHeaders: []string{"WWW-Authenticate", "Mcp-Session-Id", "Mcp-Protocol-Version"},
			})

			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(web.MiddlewareFunc(rememberVisits))

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}
	passwords, err := actions.LoadPasswordSignIn(r)
	if err != nil {
		return nil, err
	}
	props["passwords"] = passwords.On()
	if user := models.CurrentUser(r); user != nil {
		props["user"] = map[string]any{"id": user.ID, "name": user.Name, "email": user.Email, "admin": user.IsAdmin}
	}
	return props, nil
}

// rememberVisits records Inertia page visits as the session's previous URL,
// which the session middleware skips as AJAX. Browsers may send no Referer,
// and redirects back, including after a validation error, then fall back to
// that URL; without this they return to the last full page load.
func rememberVisits(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if r.Method == http.MethodGet && r.Header.Get("X-Inertia") != "" && !r.IsPrefetch() && (res.Status == 0 || res.Status == http.StatusOK) {
		r.Session().SetPreviousURL(r.FullURL())
	}
	return res
}
