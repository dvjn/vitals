package records

import (
	"context"
	"net/url"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/home"
	"app/handlers/lists"
	"app/models"
	"app/warehouse"
)

// Which names the stored rows to list: a kind of a source, and with ?day=
// only those recorded on that day in the timezone of ?tz=.
type Which struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Day    string `json:"day"`
	TZ     string `json:"tz"`
}

type lastImport struct {
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// Index lists a kind's stored rows as the raw store holds them, every
// revision, a page at a time. Without a kind it lists every kind the person
// holds, with its counts and each source's latest import.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	which, err := r.Query[Which]()
	if err != nil {
		return web.Fail(err)
	}
	loc := home.Timezone(r, which.TZ)

	if which.Kind == "" {
		imports, err := db.Select[lastImport](r, `
			select distinct on (kind) kind, name, status, created_at
			from imports where user_id = ?
			order by kind, created_at desc`, user.ID)
		if err != nil {
			return web.Fail(err)
		}
		return inertia.Render("Kinds", inertia.Props{
			"imports": imports,
			"inventory": inertia.Defer(func(ctx context.Context) ([]warehouse.Stock, error) {
				kinds, err := warehouse.Kinds(ctx, user.ID)
				if err != nil {
					return nil, err
				}
				return warehouse.Inventory(ctx, user.ID, kinds)
			}),
		})
	}
	var from, to *time.Time
	if start, err := warehouse.StartOfDay(which.Day, loc); err == nil {
		end := start.AddDate(0, 0, 1)
		from, to = &start, &end
	} else {
		which.Day = ""
	}
	rows, err := warehouse.Records(r, user.ID, which.Source, which.Kind, from, to, r.Page(lists.PageSize))
	if err != nil {
		return web.Fail(err)
	}
	keep := url.Values{"source": {which.Source}, "kind": {which.Kind}}
	if which.Day != "" {
		keep.Set("day", which.Day)
		keep.Set("tz", loc.String())
	}
	return inertia.Render("Records", inertia.Props{
		"source":   which.Source,
		"kind":     which.Kind,
		"day":      which.Day,
		"timezone": loc.String(),
		"rows":     rows.Appends(keep),
	})
}
