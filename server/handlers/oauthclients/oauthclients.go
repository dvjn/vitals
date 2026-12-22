package oauthclients

import (
	"net/http"
	"strings"

	"go.laravel.com/web"

	"app/oauth"
)

// Registration is a client's registration request (RFC 7591 §2). Fields the
// server doesn't use are ignored.
type Registration struct {
	RedirectURIs            []string `json:"redirect_uris"`
	ClientName              string   `json:"client_name"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
}

// Store registers a public client: one that proves itself with PKCE rather
// than a secret.
func Store(r *web.Request) *web.Response {
	reg, err := r.JSON[Registration]()
	if err != nil {
		return refuse("invalid_client_metadata", "The body must be a JSON object.")
	}
	if len(reg.RedirectURIs) == 0 || len(reg.RedirectURIs) > 10 {
		return refuse("invalid_redirect_uri", "Give from 1 to 10 redirect URIs.")
	}
	for _, uri := range reg.RedirectURIs {
		if len(uri) > 2000 {
			return refuse("invalid_redirect_uri", "A redirect URI is too long.")
		}
		if err := oauth.CheckRedirectURI(uri); err != nil {
			return refuse("invalid_redirect_uri", uri+" "+err.Error()+".")
		}
	}
	for _, g := range reg.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			return refuse("invalid_client_metadata", "Only the authorization_code and refresh_token grants are supported.")
		}
	}
	name := strings.TrimSpace(reg.ClientName)
	if name == "" {
		name = oauth.RedirectTarget(reg.RedirectURIs[0])
	}
	if len(name) > 100 {
		name = name[:100]
	}

	client, err := oauth.Register(r, name, reg.RedirectURIs)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{
		"client_id":                  client.ClientID,
		"client_id_issued_at":        client.CreatedAt.Unix(),
		"client_name":                client.Name,
		"redirect_uris":              client.RedirectURIs.V,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func refuse(code, description string) *web.Response {
	return web.JSON(oauth.Error{Code: code, Description: description}).WithStatus(http.StatusBadRequest)
}
