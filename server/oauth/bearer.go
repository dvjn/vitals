package oauth

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Bearer lets a request through when its access token holds Scope, as the
// person the token was issued to. A request without a usable token gets a
// 401, or a 403 for a token without the scope, with a WWW-Authenticate
// challenge (RFC 6750) that names the resource's metadata when Resource, its
// path, is set (RFC 9728).
type Bearer struct {
	Scope    string
	Resource string
}

func (b Bearer) Handle(r *web.Request, next web.Next) *web.Response {
	token := r.BearerToken()
	if token == "" {
		return b.challenge(r, http.StatusUnauthorized, "")
	}
	access, err := Verify(r, token)
	if errors.Is(err, ErrInvalidToken) {
		return b.challenge(r, http.StatusUnauthorized, "invalid_token")
	}
	if err != nil {
		return web.Fail(err)
	}
	if !slices.Contains(access.Scopes, b.Scope) {
		return b.challenge(r, http.StatusForbidden, "insufficient_scope")
	}
	user, err := model.Query[models.User]().Find(r, access.UserID)
	if db.IsNotFound(err) {
		return b.challenge(r, http.StatusUnauthorized, "invalid_token")
	}
	if err != nil {
		return web.Fail(err)
	}
	return auth.Via(func(*web.Request) (*models.User, error) { return &user, nil }).Handle(r, next)
}

func (b Bearer) challenge(r *web.Request, status int, code string) *web.Response {
	value := "Bearer"
	sep := " "
	if code != "" {
		value += fmt.Sprintf(`%serror="%s"`, sep, code)
		sep = ", "
	}
	if b.Resource != "" {
		value += fmt.Sprintf(`%sresource_metadata="%s"`, sep, ResourceMetadataURL(r, b.Resource))
		sep = ", "
	}
	value += fmt.Sprintf(`%sscope="%s"`, sep, b.Scope)
	body := map[string]string{"error": code}
	if code == "" {
		body["error"] = "unauthorized"
	}
	return web.JSON(body).WithStatus(status).WithHeader("WWW-Authenticate", value)
}

// Issuer is the authorization server's issuer identifier: the app's URL.
func Issuer(r *web.Request) string {
	return config.From(r).App.URL
}

// ResourceMetadataURL is where a protected resource at the path describes
// itself (RFC 9728 §3.1).
func ResourceMetadataURL(r *web.Request, resource string) string {
	return Issuer(r) + "/.well-known/oauth-protected-resource" + resource
}
