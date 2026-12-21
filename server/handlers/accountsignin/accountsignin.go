package accountsignin

import (
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type identity struct {
	Issuer   string    `json:"issuer"`
	Subject  string    `json:"subject"`
	LinkedAt time.Time `json:"linked_at"`
}

// Edit shows how the signed-in account signs in: whether it has a password,
// and the OIDC identities linked to it.
func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	linked, err := model.Query[models.UserIdentity]().WhereEq("user_id", user.ID).OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	identities := make([]identity, 0, len(linked))
	for _, i := range linked {
		identities = append(identities, identity{Issuer: i.Issuer, Subject: i.Subject, LinkedAt: i.CreatedAt})
	}
	return inertia.Render("Account/SignIn", inertia.Props{
		"hasPassword": user.Password != nil,
		"identities":  identities,
	})
}
