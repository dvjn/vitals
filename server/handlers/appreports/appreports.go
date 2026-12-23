package appreports

import (
	"encoding/json"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
	"app/oauth"
)

// MaxBytes is the largest report the server takes.
const MaxBytes = 1 << 20

// Kinds are what a report can be about.
var Kinds = []string{"crash", "error", "log"}

// Store keeps a crash or diagnostic report an app sends about itself, for the
// token's person and app, as sent. The report is a JSON object whose kind is
// crash, error or log; its other fields are the app's own.
func Store(r *web.Request) *web.Response {
	report, err := r.JSON[map[string]json.RawMessage]()
	if err != nil {
		return web.Fail(err)
	}
	var kind string
	if err := json.Unmarshal(report["kind"], &kind); err != nil || !slices.Contains(Kinds, kind) {
		return web.Invalid("kind", "The kind must be crash, error or log.")
	}
	access, err := oauth.Verify(r, r.BearerToken())
	if err != nil {
		return web.Fail(err)
	}
	payload, err := json.Marshal(report)
	if err != nil {
		return web.Fail(err)
	}
	id, err := db.SelectOne[int64](r, `
		insert into app_reports (user_id, oauth_client_id, kind, payload, created_at)
		values (?, ?, ?, ?::jsonb, ?) returning id`,
		models.CurrentUser(r).ID, access.ClientID, kind, string(payload), date.Now(r))
	if err != nil {
		return web.Fail(err)
	}
	return web.Created(map[string]int64{"id": id})
}
