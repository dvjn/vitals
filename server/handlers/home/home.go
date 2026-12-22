package home

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/activities"
	"app/models"
	"app/warehouse"
)

const (
	// recentCount is how many activities the home page lists.
	recentCount = 10
	// dayCount is the most activities a day shows.
	dayCount = 20
)

type shown struct {
	activities.Activity
	Route     [][2]float64 `json:"route"`
	HeartRate []float64    `json:"heart_rate"`
	Speed     []float64    `json:"speed"`
}

type lastImport struct {
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type day struct {
	*warehouse.Day
	Activities []shown `json:"activities"`
}

// Where is the day the page opens at: ?day=2006-01-02, the day of the latest
// record without one, read in the timezone of ?tz=, which the session keeps
// for visits without one.
type Where struct {
	Day string `json:"day"`
	TZ  string `json:"tz"`
}

// Show is what the person's warehouse holds, as stored: one day's records on
// a timeline with that day's activities, the month around it, the latest
// activities, and every kind with its counts and each source's latest import.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	where, err := r.Query[Where]()
	if err != nil {
		return web.Fail(err)
	}
	loc := Timezone(r, where.TZ)

	kinds, err := warehouse.Kinds(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	latest := date.Now(r)
	if at := warehouse.Latest(kinds); at != nil {
		latest = *at
	}
	on := where.Day
	if _, err := warehouse.StartOfDay(on, loc); err != nil {
		on = latest.In(loc).Format(time.DateOnly)
	}
	var sources []string
	for _, k := range kinds {
		if k.Kind == "activity_file" {
			sources = append(sources, k.Source)
		}
	}

	imports, err := db.Select[lastImport](r, `
		select distinct on (kind) kind, name, status, created_at
		from imports where user_id = ?
		order by kind, created_at desc`, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Home", inertia.Props{
		"empty":    len(kinds) == 0,
		"timezone": loc.String(),
		"latest":   latest.In(loc).Format(time.DateOnly),
		"imports":  imports,
		"day": func(ctx context.Context) (day, error) {
			held, err := warehouse.ReadDay(ctx, user.ID, kinds, on, loc)
			if err != nil {
				return day{}, err
			}
			started, err := activities.Between(ctx, user.ID, sources, held.From, held.To, dayCount)
			if err != nil {
				return day{}, err
			}
			list, err := withTracks(ctx, user.ID, started)
			return day{Day: held, Activities: list}, err
		},
		"month": func(ctx context.Context) (*warehouse.Month, error) {
			return warehouse.ReadMonth(ctx, user.ID, kinds, on, loc)
		},
		"recent": func(ctx context.Context) ([]shown, error) {
			recent, err := activities.Recent(ctx, user.ID, sources, recentCount)
			if err != nil {
				return nil, err
			}
			return withTracks(ctx, user.ID, recent)
		},
		"inventory": inertia.Defer(func(ctx context.Context) ([]warehouse.Stock, error) {
			return warehouse.Inventory(ctx, user.ID, kinds)
		}),
	})
}

func withTracks(ctx context.Context, userID int64, list []activities.Activity) ([]shown, error) {
	out := make([]shown, len(list))
	for i, a := range list {
		track, err := activities.Track(ctx, userID, a)
		if err != nil {
			return nil, err
		}
		out[i] = shown{Activity: a, Route: track.Route, HeartRate: track.HeartRate, Speed: track.Speed}
	}
	return out, nil
}

// Timezone is the timezone days are read in: the one named, which the
// session then keeps, else the session's, else UTC.
func Timezone(r *web.Request, name string) *time.Location {
	if name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			r.Session().Put("timezone", name)
			return loc
		}
	}
	if kept, ok := r.Session().Get("timezone").(string); ok {
		if loc, err := time.LoadLocation(kept); err == nil {
			return loc
		}
	}
	return time.UTC
}
