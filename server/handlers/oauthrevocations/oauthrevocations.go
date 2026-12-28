package oauthrevocations

import (
	"go.laravel.com/web"

	"app/oauth"
)

// Revocation is a revocation request's form.
type Revocation struct {
	ClientID string `json:"client_id"`
	Token    string `json:"token"`
}

// Store revokes a token its client holds (RFC 7009). It answers 200 for a
// token that's unknown or already revoked.
func Store(r *web.Request) *web.Response {
	in, err := r.Bind[Revocation]()
	if err != nil {
		return web.Fail(err)
	}
	client, err := oauth.FindClient(r, in.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	if client == nil {
		return web.JSON(oauth.Error{Code: "invalid_client", Description: "Unknown client_id."}).WithStatus(401)
	}
	if err := oauth.Revoke(r, client, in.Token); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{})
}
