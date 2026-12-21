package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func firstAccount(email string) url.Values {
	return url.Values{
		"name":                  {"Priya Shah"},
		"email":                 {email},
		"password":              {"correct horse"},
		"password_confirmation": {"correct horse"},
	}
}

func TestAFreshInstanceMakesTheFirstAccount(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirect("/login")
	client.Get("/login").AssertOK().AssertInertia("SignIn").AssertProp("setup", true)

	client.Post("/accounts", firstAccount("Priya@Example.test")).AssertRedirect("/").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "priya@example.test", "name": "Priya Shah", "is_admin": true})
	client.Get("/").AssertOK().AssertInertia("Home").AssertProp("user.admin", true)
}

func TestTheFirstAccountNeedsAValidForm(t *testing.T) {
	client := tests.New(t)

	form := firstAccount("not an email")
	form.Set("password_confirmation", "something else")
	client.Post("/accounts", form).AssertInvalid("email", "password").AssertGuest()
	client.AssertDatabaseEmpty("users")
}

func TestTheFirstAccountCanOnlyBeMadeOnce(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User)

	client.Get("/login").AssertProp("setup", false)
	client.Post("/accounts", firstAccount("mallory@example.test")).AssertNotFound().AssertGuest()
	client.AssertDatabaseMissing("users", db.Values{"email": "mallory@example.test"})
}

func TestTheFirstAccountFormIsThrottled(t *testing.T) {
	client := tests.New(t)

	for range 5 {
		client.Post("/accounts", url.Values{}).AssertInvalid("email")
	}
	client.Post("/accounts", firstAccount("priya@example.test")).AssertStatus(429)
	client.AssertDatabaseEmpty("users")
}
