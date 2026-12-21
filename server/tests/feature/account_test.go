package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestTheAccountPagesNeedASignedInUser(t *testing.T) {
	client := tests.New(t)

	client.Get("/account").AssertRedirect("/login")
	client.Get("/account/password").AssertRedirect("/login")
	client.Patch("/account", url.Values{"name": {"X"}}).AssertRedirect("/login")
}

func TestPeopleEditTheirProfile(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	taken := client.Create(factories.User)

	client.ActingAs(&user).Get("/account").AssertOK().AssertInertia("Account/Profile").
		AssertProp("account.email", user.Email).AssertProp("account.name", user.Name)

	client.ActingAs(&user).Patch("/account", url.Values{"name": {""}, "email": {taken.Email}}).
		AssertInvalid("name", "email")
	client.ActingAs(&user).Patch("/account", url.Values{"name": {"New Name"}, "email": {user.Email}}).AssertValid()
	client.ActingAs(&user).From("/account").Patch("/account", url.Values{"name": {"New Name"}, "email": {"New@Example.test"}}).
		AssertRedirect("/account")
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "name": "New Name", "email": "new@example.test"})
}

func TestPeopleChangeTheirPassword(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/account/password").AssertOK().AssertInertia("Account/Password").AssertProp("hasPassword", true)
	client.ActingAs(&user).Put("/account/password", url.Values{
		"current_password": {"wrong"}, "password": {"battery staple"}, "password_confirmation": {"battery staple"},
	}).AssertInvalid("current_password")
	client.ActingAs(&user).Put("/account/password", url.Values{
		"current_password": {password}, "password": {"battery staple"}, "password_confirmation": {"battery stable"},
	}).AssertInvalid("password")
	client.ActingAs(&user).Put("/account/password", url.Values{
		"current_password": {password}, "password": {"battery staple"}, "password_confirmation": {"battery staple"},
	}).AssertValid()

	client.Post("/logout", nil)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"battery staple"}}).AssertAuthenticatedAs(&user)
}

func TestAnSSOOnlyAccountSetsItsFirstPassword(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User.State(factories.SSOOnly))

	client.ActingAs(&user).Get("/account/password").AssertProp("hasPassword", false)
	client.ActingAs(&user).Put("/account/password", url.Values{
		"password": {"battery staple"}, "password_confirmation": {"battery staple"},
	}).AssertValid()

	client.Post("/logout", nil)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"battery staple"}}).AssertAuthenticatedAs(&user)
}
