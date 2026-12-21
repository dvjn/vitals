package feature_test

import (
	"maps"
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func provider(issuer string, more url.Values) url.Values {
	form := url.Values{
		"issuer": {issuer}, "client_id": {"vitals"}, "client_secret": {"local-test"},
	}
	maps.Copy(form, more)
	return form
}

func TestOnlyAdminsOpenTheInstancesSignIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/admin/sign-in").AssertRedirect("/login")
	client.ActingAs(&user).Get("/admin/sign-in").AssertForbidden()
	client.ActingAs(&user).Put("/admin/sign-in/provider", provider("https://sso.example.test", nil)).AssertForbidden()
	client.ActingAs(&user).Delete("/admin/sign-in/provider").AssertForbidden()
	client.ActingAs(&user).Put("/admin/sign-in/new-accounts", url.Values{"on": {"true"}}).AssertForbidden()
	client.AssertDatabaseEmpty("instance_settings")
}

func TestAProviderSetByTheEnvironmentIsReadOnly(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"))
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Get("/admin/sign-in").AssertOK().AssertInertia("Admin/SignIn").
		AssertProp("sso.issuer", issuer).
		AssertProp("sso.secret_set", true).
		AssertProp("sso.auto_provision", false).
		AssertProp("sso.read_only", true).
		AssertProp("sso.configured", true).
		AssertProp("sso.stored", false).
		AssertProp("sso.locked.issuer", "OIDC_ISSUER").
		AssertProp("sso.locked.client_id", "OIDC_CLIENT_ID").
		AssertProp("sso.locked.client_secret", "OIDC_CLIENT_SECRET").
		AssertProp("sso.locked.redirect_uri", "OIDC_REDIRECT_URI").
		AssertProp("sso.locked.auto_provision", "OIDC_AUTO_PROVISION").
		AssertDontSee("local-test")

	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider("https://other.example.test", nil)).AssertForbidden()
	client.ActingAs(&boss).Put("/admin/sign-in/new-accounts", url.Values{"on": {"true"}}).AssertForbidden()
	client.AssertDatabaseEmpty("instance_settings")
}

func TestAnAdminSetsTheInstancesProviderWhileItRuns(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))

	client.Get("/login").AssertProp("sso", false)
	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.configured", false).AssertProp("sso.read_only", false).AssertProp("sso.secret_set", false).
		AssertProp("sso.redirect_uri", redirectURI).AssertPropMissing("sso.locked.issuer")

	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider(issuer, url.Values{"client_secret": {""}})).
		AssertInvalid("client_secret")
	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider("", nil)).AssertInvalid("issuer")
	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider("not a url", nil)).AssertInvalid("issuer")
	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider(issuer, nil)).AssertValid()
	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider(issuer, url.Values{"client_secret": {""}})).AssertValid()
	client.ActingAs(&boss).Put("/admin/sign-in/new-accounts", url.Values{"on": {"true"}}).AssertValid()

	client.AssertDatabaseHas("instance_settings", db.Values{"key": "oidc.issuer", "value": issuer})
	client.AssertDatabaseHas("instance_settings", db.Values{"key": "oidc.client_secret"})
	client.AssertDatabaseMissing("instance_settings", db.Values{"value": "local-test"})
	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.issuer", issuer).AssertProp("sso.configured", true).AssertProp("sso.stored", true).
		AssertProp("sso.secret_set", true).AssertProp("sso.auto_provision", true).
		AssertDontSee("local-test")

	client.Post("/logout", nil)
	client.Get("/login").AssertProp("sso", true)
	client.Get(signInAtProvider(t, client, issuer, "priya")).AssertRedirect("/").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "priya@example.test"})
}

func TestTheEnvironmentLocksOnlyWhatItSets(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, ""), envWithout("OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET"))
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.read_only", false).AssertProp("sso.configured", false).
		AssertProp("sso.locked.issuer", "OIDC_ISSUER").AssertPropMissing("sso.locked.client_id").
		AssertPropMissing("sso.locked.auto_provision")

	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider("https://ignored.example.test", nil)).AssertValid()
	client.AssertDatabaseMissing("instance_settings", db.Values{"key": "oidc.issuer"})
	client.ActingAs(&boss).Get("/admin/sign-in").
		AssertProp("sso.issuer", issuer).AssertProp("sso.client_id", "vitals").AssertProp("sso.configured", true)
}

func TestAnAdminRemovesTheSavedProvider(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider("https://sso.example.test", nil)).AssertValid()
	client.ActingAs(&boss).From("/admin/sign-in").Delete("/admin/sign-in/provider").AssertRedirect("/admin/sign-in")
	client.AssertDatabaseEmpty("instance_settings")
	client.ActingAs(&boss).Get("/admin/sign-in").AssertProp("sso.configured", false).AssertProp("sso.stored", false)
}

func TestNewAccountsNeedAProvider(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Put("/admin/sign-in/new-accounts", url.Values{"on": {"true"}}).
		AssertInvalidMessage("new_accounts", "Set up OIDC first.")
	client.AssertDatabaseEmpty("instance_settings")

	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider("https://sso.example.test", nil)).AssertValid()
	client.ActingAs(&boss).Put("/admin/sign-in/new-accounts", url.Values{"on": {"true"}}).AssertValid()
	client.ActingAs(&boss).Get("/admin/sign-in").AssertProp("sso.auto_provision", true)
	client.ActingAs(&boss).Put("/admin/sign-in/new-accounts", url.Values{"on": {"false"}}).AssertValid()
	client.ActingAs(&boss).Get("/admin/sign-in").AssertProp("sso.auto_provision", false)
}

func TestTheProviderStaysWhilePasswordsAreOff(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Put("/admin/sign-in/provider", provider("https://sso.example.test", nil)).AssertValid()
	client.ActingAs(&boss).Put("/admin/sign-in/passwords", url.Values{"on": {"false"}}).AssertValid()
	client.ActingAs(&boss).Delete("/admin/sign-in/provider").
		AssertInvalidMessage("provider", "Password sign-in is off. Turn it on before removing the provider.")
	client.AssertDatabaseHas("instance_settings", db.Values{"key": "oidc.issuer"})

	client.ActingAs(&boss).Put("/admin/sign-in/passwords", url.Values{"on": {"true"}}).AssertValid()
	client.ActingAs(&boss).Delete("/admin/sign-in/provider").AssertValid()
	client.AssertDatabaseMissing("instance_settings", db.Values{"key": "oidc.issuer"})
}
