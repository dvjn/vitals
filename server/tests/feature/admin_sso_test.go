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
		"issuer": {issuer}, "client_id": {"vitals"}, "client_secret": {"local-test"}, "auto_provision": {"true"},
	}
	maps.Copy(form, more)
	return form
}

func TestOnlyAdminsOpenTheInstancesSSO(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/admin/sso").AssertRedirect("/login")
	client.ActingAs(&user).Get("/admin/sso").AssertForbidden()
	client.ActingAs(&user).Put("/admin/sso", provider("https://sso.example.test", nil)).AssertForbidden()
	client.ActingAs(&user).Delete("/admin/sso").AssertForbidden()
	client.AssertDatabaseEmpty("instance_settings")
}

func TestAProviderSetByTheEnvironmentIsReadOnly(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t, oidcEnv(issuer, "false"))
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Get("/admin/sso").AssertOK().AssertInertia("Admin/SSO").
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

	client.ActingAs(&boss).Put("/admin/sso", provider("https://other.example.test", nil)).AssertForbidden()
	client.AssertDatabaseEmpty("instance_settings")
}

func TestAnAdminSetsTheInstancesProviderWhileItRuns(t *testing.T) {
	issuer := startMockSSO(t)
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))

	client.Get("/login").AssertProp("sso", false)
	client.ActingAs(&boss).Get("/admin/sso").
		AssertProp("sso.configured", false).AssertProp("sso.read_only", false).AssertProp("sso.secret_set", false).
		AssertProp("sso.redirect_uri", redirectURI).AssertPropMissing("sso.locked.issuer")

	client.ActingAs(&boss).Put("/admin/sso", provider(issuer, url.Values{"client_secret": {""}})).
		AssertInvalid("client_secret")
	client.ActingAs(&boss).Put("/admin/sso", provider("", nil)).AssertInvalid("issuer")
	client.ActingAs(&boss).Put("/admin/sso", provider("not a url", nil)).AssertInvalid("issuer")
	client.ActingAs(&boss).Put("/admin/sso", provider(issuer, nil)).AssertValid()
	client.ActingAs(&boss).Put("/admin/sso", provider(issuer, url.Values{"client_secret": {""}})).AssertValid()

	client.AssertDatabaseHas("instance_settings", db.Values{"key": "oidc.issuer", "value": issuer})
	client.AssertDatabaseHas("instance_settings", db.Values{"key": "oidc.client_secret"})
	client.AssertDatabaseMissing("instance_settings", db.Values{"value": "local-test"})
	client.ActingAs(&boss).Get("/admin/sso").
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

	client.ActingAs(&boss).Get("/admin/sso").
		AssertProp("sso.read_only", false).AssertProp("sso.configured", false).
		AssertProp("sso.locked.issuer", "OIDC_ISSUER").AssertPropMissing("sso.locked.client_id").
		AssertPropMissing("sso.locked.auto_provision")

	client.ActingAs(&boss).Put("/admin/sso", provider("https://ignored.example.test", url.Values{"auto_provision": {"false"}})).
		AssertValid()
	client.AssertDatabaseMissing("instance_settings", db.Values{"key": "oidc.issuer"})
	client.ActingAs(&boss).Get("/admin/sso").
		AssertProp("sso.issuer", issuer).AssertProp("sso.client_id", "vitals").AssertProp("sso.configured", true)
}

func TestAnAdminRemovesTheSavedProvider(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Put("/admin/sso", provider("https://sso.example.test", nil)).AssertValid()
	client.ActingAs(&boss).From("/admin/sso").Delete("/admin/sso").AssertRedirect("/admin/sso")
	client.AssertDatabaseEmpty("instance_settings")
	client.ActingAs(&boss).Get("/admin/sso").AssertProp("sso.configured", false).AssertProp("sso.stored", false)
}
