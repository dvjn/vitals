package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func userPath(user models.User, more ...string) string {
	path := "/admin/users/" + strconv.FormatInt(user.ID, 10)
	for _, m := range more {
		path += "/" + m
	}
	return path
}

func TestOnlyAdminsManageUsers(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.User)
	other := client.Create(factories.User)

	client.Get("/admin/users").AssertRedirect("/login")
	client.ActingAs(&member).Get("/admin").AssertRedirect("/admin/users")
	client.ActingAs(&member).Get("/admin/users").AssertForbidden()
	client.ActingAs(&member).Post("/admin/users", url.Values{"name": {"X"}, "email": {"x@example.test"}}).AssertForbidden()
	client.ActingAs(&member).Patch(userPath(other), url.Values{"admin": {"true"}}).AssertForbidden()
	client.ActingAs(&member).Delete(userPath(other)).AssertForbidden()
	client.ActingAs(&member).Put(userPath(other, "password"), url.Values{"password": {"battery staple"}}).AssertForbidden()
	client.AssertDatabaseCount("users", 2)
}

func TestAdminsListAndSearchUsers(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))
	client.Create(factories.User, func(u *models.User) { u.Name, u.Email = "Priya Shah", "priya@example.test" })
	client.Create(factories.User.State(factories.SSOOnly), func(u *models.User) { u.Name = "Zed 100%" })

	client.ActingAs(&boss).Get("/admin/users").AssertOK().AssertInertia("Admin/Users").
		AssertProp("users.total", 3).AssertProp("me", boss.ID)
	client.ActingAs(&boss).Get("/admin/users?q=PRIYA").
		AssertProp("q", "PRIYA").AssertProp("users.total", 1).
		AssertProp("users.data.0.email", "priya@example.test").
		AssertProp("users.data.0.password", true).AssertProp("users.data.0.sso", false)
	client.ActingAs(&boss).Get("/admin/users?q=100%25").
		AssertProp("users.total", 1).AssertProp("users.data.0.password", false)
}

func TestTheUserListIsPaged(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))
	client.CreateMany(50, factories.User)

	client.ActingAs(&boss).Get("/admin/users?page=2").
		AssertProp("users.total", 51).AssertProp("users.current_page", 2).AssertProp("users.last_page", 2)
}

func TestAdminsAddUsers(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).From("/admin/users").
		Post("/admin/users", url.Values{"name": {"Alex"}, "email": {"Alex@Example.test"}, "password": {"correct horse"}}).
		AssertRedirect("/admin/users")
	client.ActingAs(&boss).
		Post("/admin/users", url.Values{"name": {"Jordan"}, "email": {"jordan@example.test"}}).
		AssertValid()
	client.AssertDatabaseHas("users", db.Values{"email": "alex@example.test", "is_admin": false})
	client.AssertDatabaseHas("users", db.Values{"email": "jordan@example.test", "password": nil})

	client.ActingAs(&boss).Post("/admin/users", url.Values{"name": {"Alex"}, "email": {"alex@example.test"}}).
		AssertInvalid("email")
	client.ActingAs(&boss).Post("/admin/users", url.Values{"email": {"x@example.test"}, "password": {"short"}}).
		AssertInvalid("name", "password")

	client.Post("/logout", nil)
	client.Post("/login", url.Values{"email": {"alex@example.test"}, "password": {"correct horse"}}).AssertRedirect("/")
}

func TestAdminsMakeAndUnmakeAdmins(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))
	user := client.Create(factories.User)

	client.ActingAs(&boss).From("/admin/users").Patch(userPath(user), url.Values{"admin": {"true"}}).
		AssertRedirect("/admin/users")
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "is_admin": true})

	client.ActingAs(&boss).Patch(userPath(user), url.Values{"admin": {"false"}}).AssertValid()
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "is_admin": false})
}

func TestTheLastAdminStays(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))

	client.ActingAs(&boss).Patch(userPath(boss), url.Values{"admin": {"false"}}).
		AssertInvalidMessage("user", "This is the last admin. Make another user an admin first.")
	client.AssertDatabaseHas("users", db.Values{"id": boss.ID, "is_admin": true})

	other := client.Create(factories.User.State(factories.Admin))
	client.ActingAs(&boss).Patch(userPath(boss), url.Values{"admin": {"false"}}).AssertRedirect("/")
	client.AssertDatabaseHas("users", db.Values{"id": boss.ID, "is_admin": false})
	client.ActingAs(&other).Patch(userPath(other), url.Values{"admin": {"false"}}).AssertInvalid("user")
}

func TestAdminsRemoveUsersButNotThemselves(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))
	other := client.Create(factories.User.State(factories.Admin))
	client.Create(factories.UserIdentity, func(i *models.UserIdentity) { i.UserID = other.ID })

	client.ActingAs(&boss).Delete(userPath(boss)).AssertForbidden()
	client.AssertModelExists(&boss)

	client.ActingAs(&boss).From("/admin/users").Delete(userPath(other)).AssertRedirect("/admin/users")
	client.AssertModelMissing(&other)
	client.AssertDatabaseMissing("user_identities", db.Values{"user_id": other.ID})
}

func TestAdminsSetAUsersPassword(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User.State(factories.Admin))
	user := client.Create(factories.User.State(factories.SSOOnly))

	client.ActingAs(&boss).Put(userPath(user, "password"), url.Values{"password": {"short"}}).AssertInvalid("password")
	client.ActingAs(&boss).From("/admin/users").Put(userPath(user, "password"), url.Values{"password": {"battery staple"}}).
		AssertRedirect("/admin/users")

	client.Post("/logout", nil)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"battery staple"}}).AssertAuthenticatedAs(&user)
}
