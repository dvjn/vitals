package adminuserpasswords

import (
	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type NewPassword struct {
	Password string `json:"password"`
}

func (f *NewPassword) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password))
}

// Update sets an account's password, which signs it out everywhere.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.ManageInstance()); err != nil {
		return web.Fail(err)
	}
	user, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewPassword]()
	if err != nil {
		return web.Fail(err)
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	user.Password = &hashed
	if err := model.Save(r, &user); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
