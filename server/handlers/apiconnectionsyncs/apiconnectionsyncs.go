package apiconnectionsyncs

import (
	"net/http"

	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/connections/providers"
	"app/jobs"
	"app/models"
)

// Store queues a sync of the person's connection to a provider now.
func Store(r *web.Request) *web.Response {
	conn, err := providers.Connection(r, models.CurrentUser(r).ID, r.PathValue("provider"))
	if err != nil {
		return web.Fail(err)
	}
	if conn == nil {
		return web.JSON(map[string]string{"message": "The provider isn't connected."}).WithStatus(http.StatusNotFound)
	}
	if conn.Status == models.ConnectionRelink {
		return web.JSON(map[string]string{"message": "The provider no longer accepts this connection. Connect it again."}).
			WithStatus(http.StatusConflict)
	}
	if _, err := queue.Dispatch(r, jobs.SyncConnection{ConnectionID: conn.ID}); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]bool{"queued": true}).WithStatus(http.StatusAccepted)
}
