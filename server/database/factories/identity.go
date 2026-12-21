package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var UserIdentity = factory.New(func(fake *factory.Faker) models.UserIdentity {
	return models.UserIdentity{
		Issuer:  "https://sso.example.test",
		Subject: fake.UUID(),
	}
})
