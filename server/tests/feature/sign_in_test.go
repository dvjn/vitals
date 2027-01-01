package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// The factory's accounts have this password.
const password = "password"

func TestSigningInAndOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/login").AssertOK().AssertInertia("SignIn").AssertProp("setup", false).AssertProp("sso", false)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"wrong"}}).
		AssertInvalidMessage("password", "Wrong email or password.").AssertGuest()
	client.Post("/login", url.Values{"email": {user.Email}, "password": {password}}).
		AssertRedirect("/").AssertAuthenticatedAs(&user)
	client.Get("/login").AssertRedirect("/")

	client.Post("/logout", nil).AssertRedirect("/login").AssertGuest()
	client.Get("/").AssertRedirect("/login")
}

func TestSigningInReturnsToThePageAskedFor(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/account").AssertRedirect("/login")
	client.Post("/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/account")
}

func TestAnUnknownEmailAndAnSSOOnlyAccountGetTheSameAnswer(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User.State(factories.SSOOnly))

	for _, email := range []string{user.Email, "nobody@example.test"} {
		client.Post("/login", url.Values{"email": {email}, "password": {password}}).
			AssertInvalidMessage("password", "Wrong email or password.").AssertGuest()
	}
}

func TestWrongPasswordsAreThrottled(t *testing.T) {
	client := tests.New(t).Freeze()
	user := client.Create(factories.User)
	signIn := func(ip, password string) *webtest.Response {
		return client.WithIP(ip).Post("/login", url.Values{"email": {user.Email}, "password": {password}})
	}

	for range 5 {
		signIn("2001:db8::1", "wrong").AssertInvalidMessage("password", "Wrong email or password.")
	}
	// A client has a whole IPv6 network to send from.
	for _, ip := range []string{"2001:db8::1", "2001:db8::2"} {
		signIn(ip, password).AssertInvalidMessage("password", "Too many tries. Wait 12 seconds.").AssertGuest()
	}
	signIn("2001:db8:0:1::1", password).AssertRedirect("/").AssertAuthenticatedAs(&user)
}

func TestTheSignInPageOffersSSOOnceConfigured(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	client.Create(factories.User)

	client.Get("/login").AssertProp("sso", true)
}

func TestTheEmailStepLeadsToThePasswordStep(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/login").AssertInertia("SignIn").AssertProp("step", "email").AssertProp("email", "")
	client.Post("/login/email", url.Values{"email": {"not an email"}}).AssertInvalid("email")
	client.Post("/login/email", url.Values{"email": {strings.ToUpper(user.Email)}}).AssertRedirect("/login/password")
	client.Get("/login/password").AssertOK().AssertInertia("SignIn").
		AssertProp("step", "password").AssertProp("email", user.Email)
	client.Get("/login").AssertProp("email", user.Email)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/")
}

func TestThePasswordStepNeedsAnEmailFirst(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User)

	client.Get("/login/password").AssertRedirect("/login")
}

func TestAnUnknownEmailGetsThePasswordStep(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	client.Create(factories.User)

	client.Post("/login/email", url.Values{"email": {"nobody@example.test"}}).AssertRedirect("/login/password")
}

func TestAnAccountWithoutAPasswordGoesToTheProvider(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	user := client.Create(factories.User.State(factories.SSOOnly))
	client.Create(factories.UserIdentity, func(i *models.UserIdentity) { i.UserID = user.ID })

	client.Post("/login/email", url.Values{"email": {user.Email}}).
		AssertRedirect("/auth/oidc?" + url.Values{"login_hint": {user.Email}}.Encode())
}

func TestWithPasswordsOffEveryEmailGoesToTheProvider(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"), passwordsEnv("false"))
	user := client.Create(factories.User)

	client.Get("/login").AssertInertia("SignIn").AssertProp("passwords", false).AssertProp("sso", true)
	for _, email := range []string{user.Email, "nobody@example.test"} {
		client.Post("/login/email", url.Values{"email": {email}}).
			AssertRedirect("/auth/oidc?" + url.Values{"login_hint": {email}}.Encode())
	}
	client.Get("/login/password").AssertRedirect("/login")
}

func TestTheProviderGetsTheEmailAsALoginHint(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))

	client.Get("/auth/oidc?login_hint=" + url.QueryEscape("sam@example.test")).
		AssertRedirectContains(issuer + "/authorize").
		AssertRedirectContains("login_hint=sam%40example.test")
}
