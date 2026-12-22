package home

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/activities"
	"app/models"
)

// recentCount is how many activities the home page lists.
const recentCount = 10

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

// Show is what the person's warehouse holds: their records by source and
// kind with each source's latest import, and their latest activities as their
// files recorded them, each with its route and its heart rate and speed over
// time.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	kinds, err := actions.RawKinds(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	imports, err := db.Select[lastImport](r, `
		select distinct on (kind) kind, name, status, created_at
		from imports where user_id = ?
		order by kind, created_at desc`, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	recent, err := activities.Recent(r, user.ID, recentCount)
	if err != nil {
		return web.Fail(err)
	}
	list := make([]shown, len(recent))
	for i, a := range recent {
		track, err := activities.Track(r, user.ID, a)
		if err != nil {
			return web.Fail(err)
		}
		list[i] = shown{Activity: a, Route: track.Route, HeartRate: track.HeartRate, Speed: track.Speed}
	}

	return inertia.Render("Home", inertia.Props{
		"kinds":   kinds,
		"imports": imports,
		"recent":  list,
	})
}
