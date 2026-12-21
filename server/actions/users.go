package actions

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
)

// ErrLastAdmin refuses a change that would leave the instance without an
// admin.
var ErrLastAdmin = errors.New("the instance needs at least one admin")

// CreateUser makes an account. Without a password it signs in only through
// SSO. The first account, however it's made, is an instance admin.
func CreateUser(ctx context.Context, name, email, password string, admin bool) (*models.User, error) {
	first, err := FirstAccount(ctx)
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx)
	user := models.User{
		Name:            name,
		Email:           email,
		EmailVerifiedAt: &now,
		IsAdmin:         admin || first,
	}
	if password != "" {
		hashed, err := hash.Make(ctx, password)
		if err != nil {
			return nil, err
		}
		user.Password = &hashed
	}

	return &user, model.Create(ctx, &user)
}

// FirstAccount reports whether the instance has no accounts yet.
func FirstAccount(ctx context.Context) (bool, error) {
	anyone, err := model.Query[models.User]().Exists(ctx)
	return !anyone, err
}

// SetAdmin makes an account an instance admin or not, refusing to unmake the
// last admin.
func SetAdmin(ctx context.Context, user *models.User, admin bool) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if !admin {
			if err := keepAnAdmin(ctx, user); err != nil {
				return err
			}
		}
		user.IsAdmin = admin
		return model.Save(ctx, user)
	})
}

// RemoveUser deletes an account, refusing to remove the last admin.
func RemoveUser(ctx context.Context, user *models.User) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := keepAnAdmin(ctx, user); err != nil {
			return err
		}
		return model.Delete(ctx, user)
	})
}

// keepAnAdmin locks the admins' rows, so two admins unmaking each other at
// once can't both succeed...
func keepAnAdmin(ctx context.Context, leaving *models.User) error {
	admins, err := db.Table("users").WhereEq("is_admin", true).OrderBy("id").LockForUpdate().Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}
	if slices.Equal(admins, []int64{leaving.ID}) {
		return ErrLastAdmin
	}
	return nil
}
