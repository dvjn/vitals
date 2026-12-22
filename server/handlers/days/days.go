package days

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/activities"
	"app/handlers/home"
	"app/models"
	"app/warehouse"
)

// activityCount is the most activities a day shows.
const activityCount = 20

type day struct {
	*warehouse.Day
	Activities []home.Shown `json:"activities"`
}

// Where is the day to show: ?day=2006-01-02, the day of the latest record
// without one, read in the timezone of ?tz=.
type Where struct {
	Day string `json:"day"`
	TZ  string `json:"tz"`
}

// Show is one day of the person's warehouse: its records on a timeline with
// the activities that started in it, and the calendar month around it.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	where, err := r.Query[Where]()
	if err != nil {
		return web.Fail(err)
	}
	loc := home.Timezone(r, where.TZ)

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

	return inertia.Render("Day", inertia.Props{
		"timezone": loc.String(),
		"latest":   latest.In(loc).Format(time.DateOnly),
		"day": func(ctx context.Context) (day, error) {
			held, err := warehouse.ReadDay(ctx, user.ID, kinds, on, loc)
			if err != nil {
				return day{}, err
			}
			started, err := activities.Between(ctx, user.ID, home.ActivitySources(kinds), held.From, held.To, activityCount)
			if err != nil {
				return day{}, err
			}
			list, err := home.WithTracks(ctx, user.ID, started)
			return day{Day: held, Activities: list}, err
		},
		"month": func(ctx context.Context) (*warehouse.Month, error) {
			return warehouse.ReadMonth(ctx, user.ID, kinds, on, loc)
		},
	})
}
