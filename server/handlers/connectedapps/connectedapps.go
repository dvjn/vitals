package connectedapps

import (
	"net/http"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/oauth"
)

type app struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Target     string     `json:"target"`
	Scopes     []string   `json:"scopes"`
	ApprovedAt time.Time  `json:"approved_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// Index lists the apps the person approved: what each may do, when they
// approved it, and when it last used its access.
func Index(r *web.Request) *web.Response {
	rows, err := db.Select[struct {
		ID           int64
		Name         string
		RedirectURIs db.JSON[[]string]
		Scopes       string
		CreatedAt    time.Time
		LastUsedAt   *time.Time
	}](r, `
		select g.id, c.name, c.redirect_uris, g.scopes, g.created_at, g.last_used_at
		from oauth_grants g join oauth_clients c on c.id = g.oauth_client_id
		where g.user_id = ?
		order by coalesce(g.last_used_at, g.created_at) desc, g.id`, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	apps := make([]app, 0, len(rows))
	for _, row := range rows {
		target := ""
		if len(row.RedirectURIs.V) > 0 {
			target = oauth.RedirectTarget(row.RedirectURIs.V[0])
		}
		apps = append(apps, app{
			ID: row.ID, Name: row.Name, Target: target, Scopes: strings.Fields(row.Scopes),
			ApprovedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt,
		})
	}
	return inertia.Render("Account/Apps", inertia.Props{"apps": apps, "scopes": oauth.Scopes})
}

// Destroy revokes an app's access: its approval, and every code and token
// issued under it. Connecting the app again asks for consent again.
func Destroy(r *web.Request) *web.Response {
	grant, err := model.FromRoute[models.OAuthGrant](r, "app")
	if err != nil {
		return web.Fail(err)
	}
	if grant.UserID != models.CurrentUser(r).ID {
		return web.Abort(http.StatusNotFound)
	}
	if err := model.Delete(r, &grant); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
