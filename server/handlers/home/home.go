package home

import (
	"context"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/activities"
	"app/models"
	"app/warehouse"
)

// recentCount is how many activities the home page shows.
const recentCount = 6

// Shown is an activity with its track.
type Shown struct {
	activities.Activity
	Route     [][2]float64 `json:"route"`
	HeartRate []float64    `json:"heart_rate"`
	Speed     []float64    `json:"speed"`
}

// Where is the timezone days are read in, ?tz=, which the session keeps for
// visits without one.
type Where struct {
	TZ string `json:"tz"`
}

// Show is a glance at what the person's warehouse holds: the latest sleep,
// the latest day of steps, resting heart rate and heart rate variability,
// and the latest activities with their tracks.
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
	return inertia.Render("Home", inertia.Props{
		"empty":    len(kinds) == 0,
		"timezone": loc.String(),
		"highlights": func(ctx context.Context) (*warehouse.Highlights, error) {
			return warehouse.ReadHighlights(ctx, user.ID, kinds, loc)
		},
		"recent": func(ctx context.Context) ([]Shown, error) {
			recent, err := activities.Recent(ctx, user.ID, ActivitySources(kinds), recentCount)
			if err != nil {
				return nil, err
			}
			return WithTracks(ctx, user.ID, recent)
		},
	})
}

// ActivitySources is the sources the kinds hold activity files of.
func ActivitySources(kinds []warehouse.Kind) []string {
	var sources []string
	for _, k := range kinds {
		if k.Kind == "activity_file" {
			sources = append(sources, k.Source)
		}
	}
	return sources
}

// WithTracks reads each activity's track.
func WithTracks(ctx context.Context, userID int64, list []activities.Activity) ([]Shown, error) {
	out := make([]Shown, len(list))
	for i, a := range list {
		track, err := activities.Track(ctx, userID, a)
		if err != nil {
			return nil, err
		}
		out[i] = Shown{Activity: a, Route: track.Route, HeartRate: track.HeartRate, Speed: track.Speed}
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
