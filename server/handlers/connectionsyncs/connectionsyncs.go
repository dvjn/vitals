package connectionsyncs

import (
	"net/http"

	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/connections/providers"
	"app/jobs"
	"app/models"
)

// Store queues a sync of the person's connection to a provider now, from
// the Connections page (Sync Now). A connection the provider refused syncs
// only once connected again.
func Store(r *web.Request) *web.Response {
	conn, err := providers.Connection(r, models.CurrentUser(r).ID, r.PathValue("provider"))
	if err != nil {
		return web.Fail(err)
	}
	if conn == nil {
		return web.Abort(http.StatusNotFound)
	}
	if conn.Status == models.ConnectionRelink {
		return web.Abort(http.StatusConflict)
	}
	if _, err := queue.Dispatch(r, jobs.SyncConnection{ConnectionID: conn.ID}); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
