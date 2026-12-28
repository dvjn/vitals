package account

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	return inertia.Render("Account/Profile", inertia.Props{
		"account": map[string]any{"name": user.Name, "email": user.Email},
	})
}

type Profile struct {
	Name  string `json:"name"`
	Email string `json:"email" transform:"lowercase"`
}

func (f *Profile) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]().Ignore(models.CurrentUser(r))),
	), nil
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Profile]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	user.Name, user.Email = form.Name, form.Email
	if err := model.Save(r, user); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
