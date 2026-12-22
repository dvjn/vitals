package oauthtokens

import (
	"errors"

	"go.laravel.com/web"

	"app/oauth"
)

// TokenRequest is a token request's form (RFC 6749 §4.1.3, §6).
type TokenRequest struct {
	GrantType    string `json:"grant_type"`
	ClientID     string `json:"client_id"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	CodeVerifier string `json:"code_verifier"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// Store is the token endpoint: it trades an authorization code, or a refresh
// token, for tokens. Clients are public, named by client_id.
func Store(r *web.Request) *web.Response {
	in, err := r.Bind[TokenRequest]()
	if err != nil {
		return answer(nil, &oauth.Error{Code: "invalid_request", Description: "The body must be a form."})
	}
	client, err := oauth.FindClient(r, in.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	if client == nil {
		return answer(nil, &oauth.Error{Code: "invalid_client", Description: "Unknown client_id."})
	}
	switch in.GrantType {
	case "authorization_code":
		return answer(oauth.Exchange(r, client, in.Code, in.RedirectURI, in.CodeVerifier))
	case "refresh_token":
		return answer(oauth.Refresh(r, client, in.RefreshToken, in.Scope))
	default:
		return answer(nil, &oauth.Error{Code: "unsupported_grant_type", Description: "Use authorization_code or refresh_token."})
	}
}

func answer(tokens *oauth.Tokens, err error) *web.Response {
	if oauthErr, ok := errors.AsType[*oauth.Error](err); ok {
		return web.JSON(oauthErr).WithStatus(oauthErr.Status()).WithHeader("Cache-Control", "no-store")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(tokens).WithHeader("Cache-Control", "no-store")
}
