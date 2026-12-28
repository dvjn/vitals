package mcpserver

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"

	"app/measures"
)

type overviewInput struct {
	Timezone string `json:"timezone,omitempty" jsonschema:"IANA name or offset such as +05:30; the person's latest when not given"`
}

type overviewOutput struct {
	Today    string              `json:"today"`
	Timezone string              `json:"timezone" jsonschema:"the timezone used; an offset is the one of the person's latest records"`
	Sources  []heldSource        `json:"sources"`
	Measures []heldMeasure       `json:"measures"`
	Sleep    *heldSessions       `json:"sleep,omitempty"`
	Workouts *heldSessions       `json:"workouts,omitempty"`
	RawKinds map[string][]string `json:"raw_kinds" jsonschema:"each source's raw kinds, with how many records and their first and last dates in UTC"`
	Note     string              `json:"note,omitempty"`
}

type heldSource struct {
	Source       string `json:"source"`
	Arrives      string `json:"arrives" jsonschema:"how its records get here"`
	LastReceived string `json:"last_received,omitempty" jsonschema:"when its last new or changed record arrived"`
	LastSynced   string `json:"last_synced,omitempty" jsonschema:"when the server last finished asking it for new records"`
	Status       string `json:"status,omitempty"`
	Records      int64  `json:"records"`
}

type heldMeasure struct {
	Measure   string              `json:"measure"`
	Unit      string              `json:"unit"`
	Aggregate string              `json:"day_value" jsonschema:"what a day's value is: sum or avg"`
	First     string              `json:"first"`
	Last      string              `json:"last"`
	Latest    float64             `json:"latest" jsonschema:"the value on the last day; a sum may still grow today"`
	Origins   map[string][]string `json:"origins" jsonschema:"the devices and apps that recorded it, by source"`
}

type heldSessions struct {
	Count  int            `json:"count"`
	First  string         `json:"first"`
	Last   string         `json:"last"`
	Sports map[string]int `json:"sports,omitempty"`
}

const buildingNote = "History is still being read into measures, so older days, sleeps, workouts and counts may be missing for now; raw records are complete."

func (t tools) overview(ctx context.Context, in overviewInput) (overviewOutput, error) {
	loc, err := t.zone(ctx, in.Timezone)
	if err != nil {
		return overviewOutput{}, err
	}
	out := overviewOutput{
		Today: time.Now().In(loc).Format(time.DateOnly), Timezone: loc.String(),
		Sources: []heldSource{}, Measures: []heldMeasure{}, RawKinds: map[string][]string{},
	}

	held, err := measures.Inventory(ctx, t.userID)
	if err != nil {
		return out, err
	}
	links, err := t.links(ctx)
	if err != nil {
		return out, err
	}
	received := map[string]time.Time{}
	for _, k := range held {
		dates := "no dates"
		if k.First != nil && k.Last != nil {
			dates = *k.First + " to " + *k.Last
		}
		out.RawKinds[k.Source] = append(out.RawKinds[k.Source], fmt.Sprintf("%s: %d, %s", k.Kind, k.Records, dates))
		if n := len(out.Sources); n == 0 || out.Sources[n-1].Source != k.Source {
			s := heldSource{Source: k.Source, Arrives: "imported from files the person uploads"}
			if k.Source == "health_connect" {
				s.Arrives = "sent by the person's phone"
			}
			if link, ok := links[k.Source]; ok {
				s.Arrives, s.Status = "synced from the service every few hours", link.Status
				if link.LastSyncAt != nil {
					s.LastSynced = clock(*link.LastSyncAt, loc)
				}
			}
			out.Sources = append(out.Sources, s)
		}
		s := &out.Sources[len(out.Sources)-1]
		s.Records += k.Records
		if k.LastReceived.After(received[k.Source]) {
			received[k.Source] = k.LastReceived
			s.LastReceived = clock(k.LastReceived, loc)
		}
	}

	for i := range measures.Map {
		m := &measures.Map[i]
		h, err := t.held(ctx, m, loc)
		if err != nil {
			return out, err
		}
		if h != nil {
			out.Measures = append(out.Measures, *h)
		}
	}
	for _, kind := range []string{measures.Sleep, measures.Workout} {
		all, err := measures.Sessions(ctx, t.userID, kind, time.Unix(0, 0), time.Now().AddDate(0, 0, 2))
		if err != nil {
			return out, err
		}
		if len(all) == 0 {
			continue
		}
		s := &heldSessions{Count: len(all), First: all[len(all)-1].End.In(loc).Format(time.DateOnly), Last: all[0].End.In(loc).Format(time.DateOnly)}
		if kind == measures.Sleep {
			out.Sleep = s
			continue
		}
		s.Sports = map[string]int{}
		for _, w := range all {
			s.Sports[measures.SportName(w.Sport)]++
		}
		out.Workouts = s
	}
	out.Note, err = t.building(ctx)
	return out, err
}

// building is a note for a person whose history isn't all read yet.
func (t tools) building(ctx context.Context) (string, error) {
	unread, err := measures.Unread(ctx, t.userID)
	if err != nil || unread == 0 {
		return "", err
	}
	return buildingNote, nil
}

func (t tools) held(ctx context.Context, m *measures.Measure, loc *time.Location) (*heldMeasure, error) {
	last, err := measures.Latest(ctx, t.userID, m, loc)
	if err != nil || last == nil {
		return nil, err
	}
	first, err := measures.First(ctx, t.userID, m, loc)
	if err != nil {
		return nil, err
	}
	days, err := measures.Daily(ctx, t.userID, m, *last, *last, measures.Only{})
	if err != nil || len(days) == 0 {
		return nil, err
	}
	origins, err := measures.Origins(ctx, t.userID, m)
	if err != nil {
		return nil, err
	}
	h := &heldMeasure{Measure: m.Name, Unit: m.Unit, Aggregate: m.Aggregate, First: first.Format(time.DateOnly),
		Last: last.Format(time.DateOnly), Latest: round(days[0].Totals[0].Value(m.Aggregate)), Origins: map[string][]string{}}
	for _, o := range origins {
		h.Origins[o.Source] = appendNew(h.Origins[o.Source], o.Origin)
	}
	return h, nil
}

func appendNew(list []string, value string) []string {
	for _, v := range list {
		if v == value {
			return list
		}
	}
	return append(list, value)
}

type link struct {
	Status     string
	LastSyncAt *time.Time
}

// links is the person's connections, by the source their records are of.
func (t tools) links(ctx context.Context) (map[string]link, error) {
	rows, err := db.Select[struct {
		Provider string
		link
	}](ctx, `select provider, status, last_sync_at from connections where user_id = ?`, t.userID)
	if err != nil {
		return nil, err
	}
	out := map[string]link{}
	for _, r := range rows {
		out[r.Provider] = r.link
	}
	return out, nil
}
