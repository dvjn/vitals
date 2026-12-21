package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var User = factory.New(func(fake *factory.Faker) models.User {
	return models.User{
		Name:            fake.Name(),
		Email:           fake.Unique().Email(),
		EmailVerifiedAt: new(fake.Now()),
		Password:        new(fake.Password()),
	}
})

func Unverified(_ *factory.Faker, user *models.User) {
	user.EmailVerifiedAt = nil
}

func Admin(_ *factory.Faker, user *models.User) {
	user.IsAdmin = true
}

// SSOOnly is an account without a password.
func SSOOnly(_ *factory.Faker, user *models.User) {
	user.Password = nil
}
