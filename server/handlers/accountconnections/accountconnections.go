package accountconnections

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/connections"
	"app/connections/providers"
	"app/models"
)

// Index lists the providers the person can connect, each with its
// connection's state, and the result of a link that just came back
// (?provider=&result=). An instance admin on an instance that configures
// none is told how to configure one.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	entries, err := providers.Entries(r, user.ID, connections.WebReturnTo)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{
		"connections": entries,
		"result":      nil,
	}
	query := r.URL.Query()
	if p := providers.Find(query.Get("provider")); p != nil && query.Get("result") != "" {
		props["result"] = map[string]string{"provider": p.Name(), "result": query.Get("result")}
	}
	if user.IsAdmin && len(providers.Available(r)) == 0 {
		var setup []map[string]any
		for _, p := range providers.All {
			setup = append(setup, map[string]any{
				"name": p.Name(), "redirect_uri": connections.CallbackURL(r, p.ID()), "variables": setupVariables[p.ID()],
			})
		}
		props["setup"] = setup
	}
	return inertia.Render("Account/Connections", props)
}

// setupVariables is the environment variables that configure each
// provider.
var setupVariables = map[string][]string{
	"google_health": {"GOOGLE_HEALTH_CLIENT_ID", "GOOGLE_HEALTH_CLIENT_SECRET"},
}

// Destroy disconnects a provider: it revokes the connection's access there
// and deletes its tokens. The records it synced stay.
func Destroy(r *web.Request) *web.Response {
	conn, err := providers.Connection(r, models.CurrentUser(r).ID, r.PathValue("provider"))
	if err != nil {
		return web.Fail(err)
	}
	if conn == nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := connections.Disconnect(r, providers.Find(conn.Provider), conn); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
