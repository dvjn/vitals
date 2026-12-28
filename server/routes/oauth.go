package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/apiconnections"
	"app/handlers/apiconnectionsyncs"
	"app/handlers/appreports"
	"app/handlers/healthconnectrecords"
	"app/handlers/oauthclients"
	"app/handlers/oauthmetadata"
	"app/handlers/oauthresourcemetadata"
	"app/handlers/oauthrevocations"
	"app/handlers/oauthtokens"
	"app/mcpserver"
	"app/oauth"
)

// OAuth holds the routes apps call rather than browsers visit: the
// authorization server's metadata and endpoints, and the MCP endpoint. They
// have no session or CSRF check.
func OAuth(route *routing.Router, cfg *config.Config) {
	route.Get("/.well-known/oauth-authorization-server", oauthmetadata.Show)
	route.Get("/.well-known/oauth-protected-resource", oauthresourcemetadata.Show)
	route.Get("/.well-known/oauth-protected-resource/mcp", oauthresourcemetadata.Show)

	route.Post("/oauth/register", oauthclients.Store).
		Middleware(middleware.ThrottlePerMinute(10).WithBucket("oauth-register"))
	route.Post("/oauth/token", oauthtokens.Store).
		Middleware(middleware.ThrottlePerMinute(60).WithBucket("oauth-token"))
	route.Post("/oauth/revoke", oauthrevocations.Store).
		Middleware(middleware.ThrottlePerMinute(60).WithBucket("oauth-revoke"))

	route.Middleware(oauth.Bearer{Scope: oauth.ScopeRead, Resource: "/mcp"}).
		Handle("/mcp", mcpserver.Handler())
}

// API holds the JSON API under /api, for apps with an access token.
func API(route *routing.Router, cfg *config.Config) {
	// A batch of a few thousand records with their samples runs to megabytes.
	route.Middleware(oauth.Bearer{Scope: oauth.ScopeWrite}).
		Post("/health-connect/records", healthconnectrecords.Store).
		Limits(web.Limits{Body: 64 << 20, Fields: web.NoLimit})

	route.Middleware(oauth.Bearer{Scope: oauth.ScopeRead}).Get("/connections", apiconnections.Index)
	route.Middleware(oauth.Bearer{Scope: oauth.ScopeWrite}).Post("/connections/{provider}/sync", apiconnectionsyncs.Store)
	route.Middleware(oauth.Bearer{Scope: oauth.ScopeWrite}, middleware.ThrottlePerMinute(30).WithBucket("app-reports")).
		Post("/diagnostics", appreports.Store).
		Limits(web.Limits{Body: appreports.MaxBytes, Fields: web.NoLimit})
}
