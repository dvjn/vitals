package apiconnections

import (
	"go.laravel.com/web"

	"app/connections"
	"app/connections/providers"
	"app/models"
)

// Index lists the providers the person can connect or has connected, for
// the Android app: each one's state, and the link that connects it and
// returns to the app.
func Index(r *web.Request) *web.Response {
	entries, err := providers.Entries(r, models.CurrentUser(r).ID, connections.AppReturnTo)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"connections": entries})
}
