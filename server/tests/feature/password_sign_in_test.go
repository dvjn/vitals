package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/tests"
)

func passwordsEnv(on string) laraveltest.Option {
	return laraveltest.Env(map[string]string{"AUTH_PASSWORDS": on})
}

func TestPasswordsStayOnWithoutSSO(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Get("/admin/sign-in").AssertProp("password_sign_in.on", true).AssertProp("password_sign_in.locked", "")
	client.ActingAs(&boss).Put("/admin/sign-in/passwords", url.Values{"on": {"false"}}).
		AssertInvalidMessage("on", "Set up OIDC before turning passwords off.")
	client.AssertDatabaseEmpty("instance_settings")
}

func TestAnAdminTurnsPasswordsOffOnceSSOIsConfigured(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	boss := client.Create(factories.User.State(factories.Admin))
	user := client.Create(factories.User)

	client.ActingAs(&boss).Put("/admin/sign-in/passwords", url.Values{"on": {"false"}}).AssertValid()
	client.AssertDatabaseHas("instance_settings", db.Values{"key": "auth.passwords", "value": "false"})
	client.ActingAs(&boss).Get("/admin/sign-in").AssertProp("password_sign_in.on", false).AssertProp("passwords", false)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {password}}).AssertForbidden().AssertGuest()

	client.ActingAs(&boss).Put("/admin/sign-in/passwords", url.Values{"on": {"true"}}).AssertValid()
	client.Post("/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/")
}

func TestOnlyAdminsTurnPasswordsOff(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"))
	user := client.Create(factories.User)

	client.ActingAs(&user).Put("/admin/sign-in/passwords", url.Values{"on": {"false"}}).AssertForbidden()
	client.AssertDatabaseEmpty("instance_settings")
}

func TestTheEnvironmentLocksPasswordSignIn(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"), passwordsEnv("false"))
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("password_sign_in.on", false).AssertProp("password_sign_in.locked", "AUTH_PASSWORDS")
	client.ActingAs(&boss).Put("/admin/sign-in/passwords", url.Values{"on": {"true"}}).AssertForbidden()
	client.AssertDatabaseEmpty("instance_settings")
}

func TestPasswordsOffWithoutSSOLeavesThemOn(t *testing.T) {
	client := tests.New(t, passwordsEnv("false"))
	user := client.Create(factories.User)

	client.Get("/login").AssertProp("passwords", true)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {password}}).AssertRedirect("/")
}

func TestWithPasswordsOffSettingAPasswordRefuses(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "true"), passwordsEnv("false"))
	boss := client.Create(factories.User.State(factories.Admin))
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/account/sign-in").AssertOK().AssertProp("passwords", false)
	client.ActingAs(&user).Put("/account/sign-in/password", url.Values{
		"current_password": {password}, "password": {"new-password-1"}, "password_confirmation": {"new-password-1"},
	}).AssertForbidden()
	client.ActingAs(&boss).Put("/admin/users/"+strconv.FormatInt(user.ID, 10)+"/password", url.Values{"password": {"new-password-1"}}).
		AssertForbidden()

	client.ActingAs(&boss).Post("/admin/users", url.Values{
		"name": {"Sam"}, "email": {"sam@example.test"}, "password": {"new-password-1"},
	}).AssertInvalidMessage("password", "Password sign-in is off. Leave it blank.")
	client.ActingAs(&boss).Post("/admin/users", url.Values{"name": {"Sam"}, "email": {"sam@example.test"}}).AssertValid()
	client.AssertDatabaseHas("users", db.Values{"email": "sam@example.test", "password": nil})
}

func TestTheFirstAccountComesFromSSOWithPasswordsOff(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"), passwordsEnv("false"))

	client.Post("/accounts", firstAccount("first@example.test")).AssertNotFound().AssertGuest()
	client.Get(signInAtProvider(t, client, issuer, "alex")).AssertRedirect("/")
	client.AssertDatabaseHas("users", db.Values{"email": "alex@example.test", "is_admin": true, "password": nil})
}
