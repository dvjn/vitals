package feature_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/dev/mocksso"
	"app/models"
	"app/tests"
)

const redirectURI = "http://localhost:8000/auth/oidc/callback"

func TestSSORoutesAreUnavailableWithoutConfiguration(t *testing.T) {
	client := tests.New(t)

	client.Get("/auth/oidc").AssertNotFound()
	client.Get("/auth/oidc/callback").AssertNotFound()
}

func TestTheCallbackRequiresASignInStartedInTheSameSession(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	client.Get("/auth/oidc/callback?code=unused&state=unknown").AssertBadRequest()
}

func TestTheCallbackRejectsAnotherState(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	callback := signInAtProvider(t, client, issuer, "priya")
	query, _ := url.ParseQuery(callback[len("/auth/oidc/callback?"):])
	query.Set("state", "forged")
	client.Get("/auth/oidc/callback?" + query.Encode()).AssertBadRequest().AssertGuest()
}

func TestSigningInProvisionsAnAccount(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	client.Create(factories.User.State(factories.Admin))

	callback := signInAtProvider(t, client, issuer, "priya")

	client.Get(callback).AssertRedirect("/").AssertAuthenticated()
	client.Get("/").AssertOK().AssertInertia("Home").AssertProp("user.name", "Priya Shah").AssertProp("user.admin", false)
	client.AssertDatabaseHas("users", db.Values{"email": "priya@example.test", "password": nil})
	client.AssertDatabaseHas("user_identities", db.Values{"issuer": issuer, "subject": "priya"})
}

func TestSigningInThroughSSOOutlivesAnIdleSession(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	client.Get(signInAtProvider(t, client, issuer, "alex")).AssertRedirect("/")

	client.Travel(30 * 24 * time.Hour)
	client.Get("/").AssertOK().AssertAuthenticated()

	client.Post("/logout", nil).AssertGuest()
	client.Get("/").AssertRedirect("/login").AssertGuest()
}

func TestTheFirstAccountMadeBySSOIsAnAdmin(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	client.Get(signInAtProvider(t, client, issuer, "alex")).AssertRedirect("/")
	client.AssertDatabaseHas("users", db.Values{"email": "alex@example.test", "is_admin": true})
}

func TestAFreshInstanceWithSSOMakesTheFirstAccountThroughIt(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"))

	client.Get("/login").AssertInertia("SignIn").AssertProp("setup", true).AssertProp("sso", true)
	client.Post("/accounts", firstAccount("mallory@example.test")).AssertNotFound().AssertGuest()
	client.Get(signInAtProvider(t, client, issuer, "alex")).AssertRedirect("/").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "alex@example.test", "is_admin": true})
}

func TestUnknownPeopleAreRefusedWithoutAutoProvisioning(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"))
	client.Create(factories.User)

	callback := signInAtProvider(t, client, issuer, "alex")

	client.Get(callback).AssertForbidden().AssertGuest()
	client.AssertDatabaseMissing("users", db.Values{"email": "alex@example.test"})
}

func TestAnExistingAccountIsLinkedByItsVerifiedEmail(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"))
	user := client.Create(factories.User, func(u *models.User) { u.Email = "jordan@example.test" })

	client.Get(signInAtProvider(t, client, issuer, "jordan")).AssertRedirect("/").AssertAuthenticatedAs(&user)
	client.AssertDatabaseHas("user_identities", db.Values{"user_id": user.ID, "issuer": issuer, "subject": "jordan"})
	client.AssertDatabaseCount("users", 1)
}

func TestALinkedIdentitySignsInAfterTheEmailChanges(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"))
	user := client.Create(factories.User, func(u *models.User) { u.Email = "someone-else@example.test" })
	client.Create(factories.UserIdentity, func(i *models.UserIdentity) {
		i.UserID, i.Issuer, i.Subject = user.ID, issuer, "jordan"
	})

	client.Get(signInAtProvider(t, client, issuer, "jordan")).AssertRedirect("/").AssertAuthenticatedAs(&user)
}

func TestACodeCannotBeUsedTwice(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	callback := signInAtProvider(t, client, issuer, "jordan")
	client.Get(callback).AssertRedirect("/")

	client.NewBrowser().Get(callback).AssertBadRequest()
}

func TestSSOSignInIsThrottled(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	for range 15 {
		client.Get("/auth/oidc").AssertRedirectContains(issuer + "/authorize")
	}
	client.Get("/auth/oidc").AssertStatus(http.StatusTooManyRequests)
}

func startMockSSO(t *testing.T) string {
	t.Helper()

	server := httptest.NewUnstartedServer(nil)
	issuer := "http://" + server.Listener.Addr().String() + "/vitals"
	handler, err := mocksso.Handler(mocksso.Config{
		Issuer:       issuer,
		ClientID:     "vitals",
		ClientSecret: "local-test",
		RedirectURI:  redirectURI,
	})
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = handler
	server.Start()
	t.Cleanup(server.Close)

	return issuer
}

func oidcEnv(issuer, autoProvision string) laraveltest.Option {
	return laraveltest.Env(map[string]string{
		"OIDC_ISSUER":         issuer,
		"OIDC_CLIENT_ID":      "vitals",
		"OIDC_CLIENT_SECRET":  "local-test",
		"OIDC_REDIRECT_URI":   redirectURI,
		"OIDC_AUTO_PROVISION": autoProvision,
	})
}

var requestIDField = regexp.MustCompile(`name="request_id" value="([^"]+)"`)

// signInAtProvider starts a sign-in, picks the person at the mock provider,
// and returns the app callback path the provider sends the browser back to.
func signInAtProvider(t *testing.T, client *laraveltest.Client, issuer, person string) string {
	t.Helper()

	authorize := client.Get("/auth/oidc").AssertRedirectContains(issuer + "/authorize").Header.Get("Location")
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	page, err := browser.Get(authorize)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	raw, err := io.ReadAll(page.Body)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	match := requestIDField.FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("the provider's page has no request ID:\n%s", body)
	}

	chosen, err := browser.PostForm(issuer+"/authorize", url.Values{"request_id": {match[1]}, "person": {person}})
	if err != nil {
		t.Fatal(err)
	}
	chosen.Body.Close()
	location, err := url.Parse(chosen.Header.Get("Location"))
	if err != nil || chosen.StatusCode != http.StatusSeeOther {
		t.Fatalf("the provider answered %d with location %q", chosen.StatusCode, chosen.Header.Get("Location"))
	}

	return location.Path + "?" + location.RawQuery
}

// envWithout blanks environment variables an earlier option set.
func envWithout(names ...string) laraveltest.Option {
	env := map[string]string{}
	for _, name := range names {
		env[name] = ""
	}
	return laraveltest.Env(env)
}
