package feature_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/bootstrap"
	"app/database/factories"
	"app/database/migrations"
	"app/oauth"
	"app/tests"
)

const (
	appRedirect = "http://127.0.0.1:33418/callback"
	verifier    = "the-code-verifier-of-a-synthetic-test-client-0123456789"
)

func challengeOf(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// registerApp registers a client the way an MCP client does, and returns its ID.
func registerApp(t *testing.T, client *laraveltest.Client, name string, redirects ...string) string {
	t.Helper()
	res := client.PostJSON("/oauth/register", map[string]any{
		"client_name":                name,
		"redirect_uris":              redirects,
		"token_endpoint_auth_method": "none",
		"grant_types":                []string{"authorization_code", "refresh_token"},
	}).AssertCreated()
	return res.JSON[map[string]any]()["client_id"].(string)
}

func authorizePath(clientID, redirect, scope string) string {
	return "/oauth/authorize?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirect},
		"code_challenge":        {challengeOf(verifier)},
		"code_challenge_method": {"S256"},
		"state":                 {"xyz"},
		"scope":                 {scope},
	}.Encode()
}

func locationOf(t *testing.T, header http.Header) url.Values {
	t.Helper()
	u, err := url.Parse(header.Get("Location"))
	if err != nil || u.Host != "127.0.0.1:33418" {
		t.Fatalf("redirected to %q, not the app", header.Get("Location"))
	}
	return u.Query()
}

func tokenRequest(client *laraveltest.Client, form url.Values) map[string]any {
	return client.Post("/oauth/token", form).AssertOK().
		AssertHeader("Cache-Control", "no-store").JSON[map[string]any]()
}

func exchange(t *testing.T, client *laraveltest.Client, clientID, code string) map[string]any {
	t.Helper()
	return exchangeAt(t, client, clientID, code, appRedirect)
}

func exchangeAt(t *testing.T, client *laraveltest.Client, clientID, code, redirect string) map[string]any {
	t.Helper()
	return tokenRequest(client, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {redirect}, "code_verifier": {verifier},
	})
}

func TestTheAuthorizationServerDescribesItself(t *testing.T) {
	client := tests.New(t)

	meta := client.Get("/.well-known/oauth-authorization-server").AssertOK().JSON[map[string]any]()
	if meta["issuer"] != "http://localhost:8000" || meta["token_endpoint"] != "http://localhost:8000/oauth/token" ||
		meta["registration_endpoint"] != "http://localhost:8000/oauth/register" {
		t.Fatalf("metadata = %v", meta)
	}
	if methods := meta["code_challenge_methods_supported"].([]any); len(methods) != 1 || methods[0] != "S256" {
		t.Fatalf("code challenge methods = %v", methods)
	}
	if scopes := meta["scopes_supported"].([]any); len(scopes) != 2 || scopes[0] != "health:read" || scopes[1] != "health:write" {
		t.Fatalf("scopes = %v", scopes)
	}

	resource := client.Get("/.well-known/oauth-protected-resource/mcp").AssertOK().JSON[map[string]any]()
	if resource["resource"] != "http://localhost:8000/mcp" || resource["authorization_servers"].([]any)[0] != "http://localhost:8000" {
		t.Fatalf("resource metadata = %v", resource)
	}
}

func TestTheMCPEndpointChallengesWithoutAToken(t *testing.T) {
	client := tests.New(t)

	mcpPing(client, "").
		AssertUnauthorized().
		AssertHeader("WWW-Authenticate",
			`Bearer resource_metadata="http://localhost:8000/.well-known/oauth-protected-resource/mcp", scope="health:read"`)
	mcpPing(client, "vat_unknown").
		AssertUnauthorized().AssertHeaderContains("WWW-Authenticate", `error="invalid_token"`)
}

func TestRegistrationTakesHTTPSLoopbackAndPrivateUseRedirects(t *testing.T) {
	client := tests.New(t)

	registerApp(t, client, "Phone", "dev.dvjn.vitals:/oauth")
	registerApp(t, client, "Desktop", "http://localhost:9000/cb", "http://[::1]/cb", "https://app.example.test/cb")
	for _, bad := range []string{"http://app.example.test/cb", "myapp:/cb", "https://app.example.test/cb#x", "/cb"} {
		res := client.PostJSON("/oauth/register", map[string]any{"client_name": "Bad", "redirect_uris": []string{bad}}).
			AssertBadRequest()
		if res.JSON[map[string]any]()["error"] != "invalid_redirect_uri" {
			t.Fatalf("%s: %s", bad, res.Body)
		}
	}
	client.AssertDatabaseCount("oauth_clients", 2)
}

func TestTheFullAuthorizationFlow(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	path := authorizePath(clientID, appRedirect, "health:read")

	// Signed out, authorizing goes through sign-in, then back to the consent screen.
	client.Get(path).AssertRedirect("/login")
	client.Post("/login", url.Values{"email": {user.Email}, "password": {password}}).
		AssertRedirect(path)
	consent := client.Get(path).AssertOK().AssertInertia("OAuth/Authorize").
		AssertProp("client", "Example Assistant").AssertProp("target", "127.0.0.1:33418").
		AssertProp("scopes.0.name", "health:read").AssertPropCount("scopes", 1)
	request := consent.Prop[string]("request")

	allowed := client.WithoutRedirects().Post("/oauth/authorize", url.Values{"request": {request}, "allow": {"1"}}).
		AssertFound()
	query := locationOf(t, allowed.Header)
	if query.Get("state") != "xyz" || query.Get("iss") != "http://localhost:8000" || query.Get("code") == "" {
		t.Fatalf("redirect query = %v", query)
	}
	client.AssertDatabaseHas("oauth_grants", db.Values{"user_id": user.ID, "scopes": "health:read"})

	tokens := exchange(t, client, clientID, query.Get("code"))
	if tokens["token_type"] != "Bearer" || tokens["scope"] != "health:read" || tokens["expires_in"] != float64(3600) {
		t.Fatalf("tokens = %v", tokens)
	}
	access, refresh := tokens["access_token"].(string), tokens["refresh_token"].(string)
	client.AssertDatabaseMissing("oauth_tokens", db.Values{"token_hash": access})

	// A code works once.
	client.Post("/oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {query.Get("code")},
		"redirect_uri": {appRedirect}, "code_verifier": {verifier},
	}).AssertBadRequest()

	// Refreshing turns the refresh token over.
	refreshed := tokenRequest(client, url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {refresh}})
	if refreshed["refresh_token"] == refresh || refreshed["access_token"] == access {
		t.Fatalf("refresh gave the same tokens: %v", refreshed)
	}
	newAccess := refreshed["access_token"].(string)
	mcpPing(client.NewBrowser(), newAccess).AssertOK()

	// Revoking the refresh token revokes the tokens issued with it.
	client.Post("/oauth/revoke", url.Values{"client_id": {clientID}, "token": {refreshed["refresh_token"].(string)}}).AssertOK()
	mcpPing(client.NewBrowser(), newAccess).AssertUnauthorized()
	client.Post("/oauth/token", url.Values{
		"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {refreshed["refresh_token"].(string)},
	}).AssertBadRequest()
}

// mcpPing pings the MCP endpoint with the access token.
func mcpPing(client *laraveltest.Client, token string) *webtest.Response {
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	return client.Do(req)
}

func refresh(client *laraveltest.Client, clientID string, token any) *webtest.Response {
	return client.NewBrowser().Post("/oauth/token", url.Values{
		"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {token.(string)},
	})
}

func refreshed(client *laraveltest.Client, clientID string, token any) map[string]any {
	return refresh(client, clientID, token).AssertOK().JSON[map[string]any]()
}

func TestAReplacedRefreshTokenRevokesTheFamilyOnceItsSuccessorWasUsed(t *testing.T) {
	uses := map[string]func(t *testing.T, client *laraveltest.Client, clientID string, successor map[string]any) (latest map[string]any){
		"access token": func(t *testing.T, client *laraveltest.Client, _ string, successor map[string]any) map[string]any {
			mcpPing(client.NewBrowser(), successor["access_token"].(string)).AssertOK()
			return successor
		},
		"access token, since pruned": func(t *testing.T, client *laraveltest.Client, _ string, successor map[string]any) map[string]any {
			mcpPing(client.NewBrowser(), successor["access_token"].(string)).AssertOK()
			client.Travel(2 * time.Hour)
			if err := oauth.PruneExpired(client.Context()); err != nil {
				t.Fatal(err)
			}
			return successor
		},
		"refresh token": func(t *testing.T, client *laraveltest.Client, clientID string, successor map[string]any) map[string]any {
			return refreshed(client, clientID, successor["refresh_token"])
		},
	}
	for name, use := range uses {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			user := client.Create(factories.User)
			clientID := registerApp(t, client, "Example Assistant", appRedirect)
			first := authorized(t, client.ActingAs(&user), clientID, "health:read")
			latest := use(t, client, clientID, refreshed(client, clientID, first["refresh_token"]))

			var logged bytes.Buffer
			logger := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
			defer slog.SetDefault(logger)
			refresh(client, clientID, first["refresh_token"]).AssertBadRequest()

			client.AssertDatabaseCount("oauth_tokens", 0)
			refresh(client, clientID, latest["refresh_token"]).AssertBadRequest()
			if line := logged.String(); strings.Count(line, "level=WARN") != 1 || !strings.Contains(line, clientID) ||
				!strings.Contains(line, "Example Assistant") || strings.Contains(line, "vrt_") {
				t.Errorf("logged %q; want one warning that names the client and no token", line)
			}
		})
	}
}

func TestARefreshWhoseAnswerWasLostCanBeRetried(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	first := authorized(t, client.ActingAs(&user), clientID, "health:read")

	lost := refreshed(client, clientID, first["refresh_token"])
	client.Travel(6 * time.Hour)
	if err := oauth.PruneExpired(client.Context()); err != nil {
		t.Fatal(err)
	}
	lostAgain := refreshed(client, clientID, first["refresh_token"])
	kept := refreshed(client, clientID, first["refresh_token"])

	// Only the last answer's access token works.
	mcpPing(client.NewBrowser(), lostAgain["access_token"].(string)).AssertUnauthorized()
	mcpPing(client.NewBrowser(), kept["access_token"].(string)).AssertOK()
	next := refreshed(client, clientID, kept["refresh_token"])
	mcpPing(client.NewBrowser(), next["access_token"].(string)).AssertOK()

	// An answer that was replaced is as good as stolen now.
	refresh(client, clientID, lost["refresh_token"]).AssertBadRequest()
	mcpPing(client.NewBrowser(), next["access_token"].(string)).AssertUnauthorized()
	client.AssertDatabaseCount("oauth_tokens", 0)
}

func TestARetriedRefreshCantAddScopes(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	first := authorized(t, client.ActingAs(&user), clientID, "health:read")
	refreshed(client, clientID, first["refresh_token"])

	client.Post("/oauth/token", url.Values{
		"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {first["refresh_token"].(string)},
		"scope": {"health:read health:write"},
	}).AssertBadRequest()
}

func TestTokensFromBeforeReceiptsWereNotedKeepWorking(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	tokens := authorized(t, client.ActingAs(&user), clientID, "health:read")
	if _, err := db.Exec(client.Context(), `update oauth_tokens set received_at = created_at`); err != nil {
		t.Fatal(err)
	}

	mcpPing(client.NewBrowser(), tokens["access_token"].(string)).AssertOK()
	next := refreshed(client, clientID, tokens["refresh_token"])
	mcpPing(client.NewBrowser(), next["access_token"].(string)).AssertOK()
}

// committed is a client whose requests commit, each on a connection of its
// own, to a database that's dropped after the test.
func committed(t *testing.T) *laraveltest.Client {
	t.Helper()
	ctx := t.Context()
	base := config.From(tests.New(t).Context()).Database.URL
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	name := strings.TrimPrefix(u.Path, "/") + "_committed"
	u.Path = "/" + name
	server, err := db.Open(db.Config{URL: base}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	drop := func() {
		if _, err := server.Exec(context.Background(), "drop database if exists "+name+" with (force)"); err != nil {
			t.Error(err)
		}
	}
	drop()
	if err := db.CreateDatabase(ctx, db.Config{URL: u.String()}, postgres.Driver); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		drop()
		_ = server.Close()
	})

	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_URL": "http://localhost:8000", "DATABASE_URL": u.String(), "DB_READ_HOSTS": "",
	}))
	if _, err := (db.Migrator{DB: db.From(client.Context()), Migrations: migrations.All}).Migrate(client.Context()); err != nil {
		t.Fatal(err)
	}
	return client
}

// together runs the requests at once and returns their statuses.
func together(requests ...func() *webtest.Response) []int {
	answers := make([]chan int, len(requests))
	for i, request := range requests {
		answers[i] = make(chan int, 1)
		go func() {
			defer close(answers[i])
			answers[i] <- request().Status
		}()
	}
	statuses := make([]int, len(requests))
	for i, answer := range answers {
		statuses[i] = <-answer
	}
	return statuses
}

func TestRefreshesAtOnceLeaveOneAccessToken(t *testing.T) {
	client := committed(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	first := authorized(t, client.ActingAs(&user), clientID, "health:read")

	requests := make([]func() *webtest.Response, 6)
	for i := range requests {
		requests[i] = func() *webtest.Response { return refresh(client, clientID, first["refresh_token"]) }
	}
	for _, status := range together(requests...) {
		if status != http.StatusOK {
			t.Errorf("status = %d, want 200", status)
		}
	}
	// The first pair's access token, and the last refresh's.
	if n, err := db.Table("oauth_tokens").Where("kind", "=", "access").Count(client.Context()); err != nil || n != 2 {
		t.Errorf("%d access tokens, %v; want 2", n, err)
	}
}

func TestAFirstUseAndARetryAtOnceDontBothGoThrough(t *testing.T) {
	client := committed(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	for range 20 {
		first := authorized(t, client.ActingAs(&user), clientID, "health:read")
		successor := refreshed(client, clientID, first["refresh_token"])
		statuses := together(
			func() *webtest.Response { return mcpPing(client.NewBrowser(), successor["access_token"].(string)) },
			func() *webtest.Response { return refresh(client, clientID, first["refresh_token"]) },
		)
		used, retried := statuses[0], statuses[1]
		if !(used == http.StatusOK && retried == http.StatusBadRequest) && !(used == http.StatusUnauthorized && retried == http.StatusOK) {
			t.Fatalf("use = %d, retry = %d; want one of them refused", used, retried)
		}
	}
}

// authorized runs the flow as a signed-in person, allowing on the consent
// screen if it shows, and returns the tokens.
func authorized(t *testing.T, client *laraveltest.Client, clientID, scope string) map[string]any {
	t.Helper()
	res := client.WithoutRedirects().Get(authorizePath(clientID, appRedirect, scope))
	if res.Status == http.StatusOK {
		request := res.Prop[string]("request")
		res = client.WithoutRedirects().Post("/oauth/authorize", url.Values{"request": {request}, "allow": {"1"}})
	}
	res.AssertFound()
	return exchange(t, client, clientID, locationOf(t, res.Header).Get("code"))
}

func TestDenyingSendsAccessDenied(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)

	request := client.ActingAs(&user).Get(authorizePath(clientID, appRedirect, "health:read")).
		AssertInertia("OAuth/Authorize").Prop[string]("request")
	res := client.ActingAs(&user).WithoutRedirects().
		Post("/oauth/authorize", url.Values{"request": {request}, "allow": {"0"}}).AssertFound()
	query := locationOf(t, res.Header)
	if query.Get("error") != "access_denied" || query.Get("state") != "xyz" || query.Has("code") {
		t.Fatalf("redirect query = %v", query)
	}
	client.AssertDatabaseCount("oauth_grants", 0)
	client.AssertDatabaseCount("oauth_codes", 0)
}

func TestAnApprovalIsRememberedForTheSameOrFewerScopes(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Phone", appRedirect)
	browser := client.ActingAs(&user)

	authorized(t, browser, clientID, "health:read health:write")

	for _, scope := range []string{"health:write", "health:read health:write", "health:read"} {
		res := browser.WithoutRedirects().Get(authorizePath(clientID, appRedirect, scope)).AssertFound()
		if locationOf(t, res.Header).Get("code") == "" {
			t.Fatalf("%s: no code", scope)
		}
	}

	// A narrower approval asks again for more.
	other := registerApp(t, client, "Reader", appRedirect)
	authorized(t, browser, other, "health:read")
	browser.Get(authorizePath(other, appRedirect, "health:read health:write")).AssertOK().
		AssertInertia("OAuth/Authorize").AssertPropCount("scopes", 2)
}

func TestRevokingAConnectedAppSignsItOutAndAsksAgain(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	browser := client.ActingAs(&user)
	tokens := authorized(t, browser, clientID, "health:read")

	apps := browser.Get("/account/apps").AssertOK().AssertInertia("Account/Apps").
		AssertProp("apps.0.name", "Example Assistant").AssertProp("apps.0.scopes.0", "health:read")
	grant := apps.Prop[int64]("apps.0.id")

	someoneElse := client.Create(factories.User)
	client.ActingAs(&someoneElse).Delete("/account/apps/" + strconv.FormatInt(grant, 10)).AssertNotFound()

	browser.Delete("/account/apps/" + strconv.FormatInt(grant, 10)).AssertRedirect("/account/apps")
	client.AssertDatabaseCount("oauth_grants", 0)
	client.AssertDatabaseCount("oauth_tokens", 0)
	mcpPing(client.NewBrowser(), tokens["access_token"].(string)).AssertUnauthorized()
	browser.Get(authorizePath(clientID, appRedirect, "health:read")).AssertOK().AssertInertia("OAuth/Authorize")
}

func TestAccessTokensExpire(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	tokens := authorized(t, client.ActingAs(&user), clientID, "health:read")

	client.Travel(61 * time.Minute)
	mcpPing(client.NewBrowser(), tokens["access_token"].(string)).AssertUnauthorized()
	tokenRequest(client, url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {tokens["refresh_token"].(string)}})
}

func TestTheTokenEndpointChecksPKCEAndTheRedirect(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	clientID := registerApp(t, client, "Example Assistant", appRedirect)
	browser := client.ActingAs(&user)
	authorized(t, browser, clientID, "health:read")

	code := func() string {
		res := browser.WithoutRedirects().Get(authorizePath(clientID, appRedirect, "health:read")).AssertFound()
		return locationOf(t, res.Header).Get("code")
	}
	for _, form := range []url.Values{
		{"code_verifier": {"a-different-verifier-of-enough-length-0123456789-abcdef"}},
		{"redirect_uri": {"http://127.0.0.1:1/other"}},
		{"client_id": {registerApp(t, client, "Other", appRedirect)}},
	} {
		req := url.Values{
			"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code()},
			"redirect_uri": {appRedirect}, "code_verifier": {verifier},
		}
		for k, v := range form {
			req[k] = v
		}
		res := client.Post("/oauth/token", req).AssertBadRequest()
		if res.JSON[map[string]any]()["error"] != "invalid_grant" {
			t.Fatalf("%v: %s", form, res.Body)
		}
	}

	// Without S256 PKCE the request goes back to the app as invalid.
	path := strings.Replace(authorizePath(clientID, appRedirect, "health:read"), "S256", "plain", 1)
	res := browser.WithoutRedirects().Get(path).AssertFound()
	if locationOf(t, res.Header).Get("error") != "invalid_request" {
		t.Fatal(res.Header.Get("Location"))
	}
	// An unregistered redirect is never followed.
	browser.Get(authorizePath(clientID, "https://evil.example.test/cb", "health:read")).AssertBadRequest()
}
