package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var User = factory.New(func(fake *factory.Faker) models.User {
	password := fake.Password()
	return models.User{
		Name:            fake.Name(),
		Email:           fake.Unique().Email(),
		EmailVerifiedAt: new(fake.Now()),
		Password:        &password,
	}
})

func Admin(_ *factory.Faker, user *models.User) {
	user.Role = "admin"
}
