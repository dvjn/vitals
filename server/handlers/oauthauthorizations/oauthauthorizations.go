package oauthauthorizations

import (
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/oauth"
)

// sessionKey holds the authorization request the consent screen answers.
const sessionKey = "oauth.pending"

// Request is an authorization request's query (RFC 6749 §4.1.1, with PKCE).
type Request struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	State               string `json:"state"`
	Scope               string `json:"scope"`
}

// pending is a checked request waiting on the person's answer.
type pending struct {
	ID          string   `json:"id"`
	ClientID    string   `json:"client_id"`
	RedirectURI string   `json:"redirect_uri"`
	Challenge   string   `json:"challenge"`
	State       string   `json:"state"`
	Scopes      []string `json:"scopes"`
}

// Create answers an authorization request from a signed-in person: with a
// code straight away for an app they approved for these scopes before, else
// with the consent screen. A request that can't name where to send its
// answer gets an error page; any other error goes back to the app.
func Create(r *web.Request) *web.Response {
	in, err := r.Query[Request]()
	if err != nil {
		return web.Fail(err)
	}
	client, err := oauth.FindClient(r, in.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	if client == nil {
		return web.Abortf(http.StatusBadRequest, "Unknown app. Connect again from the app.")
	}
	if in.RedirectURI == "" && len(client.RedirectURIs.V) == 1 {
		in.RedirectURI = client.RedirectURIs.V[0]
	}
	if !oauth.MatchRedirectURI(client.RedirectURIs.V, in.RedirectURI) {
		return web.Abortf(http.StatusBadRequest, "The app's redirect URI isn't one it registered.")
	}

	back := func(code, description string) *web.Response {
		return inertia.Location(answer(r, in.RedirectURI, in.State, url.Values{"error": {code}, "error_description": {description}}))
	}
	switch {
	case in.ResponseType != "code":
		return back("unsupported_response_type", "Only response_type=code is supported.")
	case in.CodeChallengeMethod != "S256" || len(in.CodeChallenge) < 43 || len(in.CodeChallenge) > 128:
		return back("invalid_request", "PKCE with an S256 code_challenge is required.")
	}
	scopes, err := oauth.ParseScopes(in.Scope)
	if oauthErr, ok := errors.AsType[*oauth.Error](err); ok {
		return back(oauthErr.Code, oauthErr.Description)
	}

	req := pending{
		ID: rand.Text(), ClientID: client.ClientID, RedirectURI: in.RedirectURI,
		Challenge: in.CodeChallenge, State: in.State, Scopes: scopes,
	}
	user := models.CurrentUser(r)
	approved, err := oauth.Approved(r, user.ID, client, scopes)
	if err != nil {
		return web.Fail(err)
	}
	if approved {
		return allow(r, client, req)
	}

	r.Session().Put(sessionKey, req)
	labels := make([]oauth.Scope, 0, len(scopes))
	for _, s := range oauth.Scopes {
		for _, asked := range scopes {
			if s.Name == asked {
				labels = append(labels, s)
			}
		}
	}
	return inertia.Render("OAuth/Authorize", inertia.Props{
		"request": req.ID,
		"client":  client.Name,
		"target":  oauth.RedirectTarget(in.RedirectURI),
		"scopes":  labels,
	})
}

// Decision is the consent screen's answer to the request it showed.
type Decision struct {
	Request string `json:"request"`
	Allow   bool   `json:"allow"`
}

// Store answers the request on the consent screen: Allow approves the app
// and sends it a code, Deny sends it access_denied.
func Store(r *web.Request) *web.Response {
	in, err := r.Bind[Decision]()
	if err != nil {
		return web.Fail(err)
	}
	req, ok := r.Session().Pull[pending](sessionKey)
	if !ok || req.ID != in.Request {
		return web.Abortf(http.StatusBadRequest, "This request is no longer open. Connect again from the app.")
	}
	client, err := oauth.FindClient(r, req.ClientID)
	if err != nil {
		return web.Fail(err)
	}
	if client == nil {
		return web.Abort(http.StatusBadRequest)
	}
	if !in.Allow {
		return inertia.Location(answer(r, req.RedirectURI, req.State, url.Values{
			"error": {"access_denied"}, "error_description": {"The person denied access."},
		}))
	}
	return allow(r, client, req)
}

func allow(r *web.Request, client *models.OAuthClient, req pending) *web.Response {
	code, err := oauth.Authorize(r, models.CurrentUser(r).ID, client, req.Scopes, req.RedirectURI, req.Challenge)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(answer(r, req.RedirectURI, req.State, url.Values{"code": {code}}))
}

// answer is the redirect URI with the response's parameters, the state the
// app sent, and the issuer (RFC 9207).
func answer(r *web.Request, redirectURI, state string, params url.Values) string {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return redirectURI
	}
	query := u.Query()
	for k, v := range params {
		query[k] = v
	}
	if state != "" {
		query.Set("state", state)
	}
	query.Set("iss", oauth.Issuer(r))
	u.RawQuery = query.Encode()
	return u.String()
}
