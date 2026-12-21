package feature_test

import (
	"net/url"
	"testing"

	"app/database/factories"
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
	client := tests.New(t)
	user := client.Create(factories.User)

	for range 5 {
		client.Post("/login", url.Values{"email": {user.Email}, "password": {"wrong"}}).AssertInvalid("password")
	}
	client.Post("/login", url.Values{"email": {user.Email}, "password": {password}}).
		AssertInvalid("password").AssertGuest()
}

func TestTheSignInPageOffersSSOOnceConfigured(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	client.Create(factories.User)

	client.Get("/login").AssertProp("sso", true)
}
