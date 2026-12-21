package adminusers

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/lists"
	"app/models"
)

// Index lists the instance's accounts, a page at a time, narrowed by ?q=.
func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	type account struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Admin    bool   `json:"admin"`
		Password bool   `json:"password"`
		SSO      bool   `json:"sso"`
	}
	search := lists.Search(r)
	users, err := lists.Matching(db.Table("users as u"), search, "u.name", "u.email").
		Select("u.id", "u.name", "u.email", "u.is_admin as admin").
		SelectRaw(`u.password is not null as password,
			exists (select 1 from user_identities i where i.user_id = u.id) as sso`).
		OrderBy("u.name").
		OrderBy("u.id").
		Paginate[account](r, r.Page(lists.PageSize))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Users", inertia.Props{
		"users": lists.Page(users, search),
		"q":     search,
		"me":    models.CurrentUser(r).ID,
	})
}

type NewUser struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *NewUser) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Min(8), hash.Password),
	)
}

// Store creates an account. Without a password it signs in only through SSO.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewUser]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Password != "" {
		passwords, err := actions.LoadPasswordSignIn(r)
		if err != nil {
			return web.Fail(err)
		}
		if !passwords.On() {
			return web.Invalid("password", "Password sign-in is off. Leave it blank.")
		}
	}
	if _, err := actions.CreateUser(r, form.Name, form.Email, form.Password, false); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

type Change struct {
	Admin bool `json:"admin"`
}

func (f *Change) Rules() validation.Rules {
	return validation.For(f)
}

// Update makes an account an instance admin or not. An admin who gives it up
// goes home, since the admin pages are no longer theirs.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	user, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Change]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SetAdmin(r, &user, form.Admin); err != nil {
		return refused(err)
	}
	if user.ID == models.CurrentUser(r).ID && !form.Admin {
		return web.Redirect("/")
	}
	return web.Back()
}

// Destroy removes an account. Admins can't remove their own.
func Destroy(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	user, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}
	if user.ID == models.CurrentUser(r).ID {
		return web.Abort(http.StatusForbidden)
	}
	if err := actions.RemoveUser(r, &user); err != nil {
		return refused(err)
	}
	return web.Back()
}

func refused(err error) *web.Response {
	if errors.Is(err, actions.ErrLastAdmin) {
		return web.Invalid("user", "This is the last admin. Make another user an admin first.")
	}
	return web.Fail(err)
}
