package feature_test

import (
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestTheHealthCheckResponds(t *testing.T) {
	tests.New(t).Get("/up").AssertOK()
}

func TestTheHomePageNeedsASignedInUser(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/").AssertRedirect("/login")
	client.ActingAs(&user).Get("/").AssertOK().AssertInertia("Home").
		AssertProp("user.name", user.Name).AssertProp("user.admin", false)
}
