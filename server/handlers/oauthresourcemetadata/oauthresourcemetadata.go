package oauthresourcemetadata

import (
	"go.laravel.com/web"

	"app/oauth"
)

// Show describes the MCP endpoint as a protected resource (RFC 9728): who
// issues its tokens and the scope it takes.
func Show(r *web.Request) *web.Response {
	issuer := oauth.Issuer(r)
	return web.JSON(map[string]any{
		"resource":                 issuer + "/mcp",
		"resource_name":            "Vitals",
		"authorization_servers":    []string{issuer},
		"scopes_supported":         []string{oauth.ScopeRead},
		"bearer_methods_supported": []string{"header"},
	})
}
