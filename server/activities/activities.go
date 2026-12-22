// Package activities reads a person's activities out of the raw store: one
// per original activity file of any source, as its latest revision says,
// named by the Strava archive's list when that holds it.
package activities

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/storage"

	"app/archives"
)

// Activity is one recorded activity. A value its file doesn't hold is nil.
type Activity struct {
	// ID is the SHA-256 of its original file.
	ID       string `json:"id"`
	Name     string `json:"name"`
	Sport    string `json:"sport"`
	SubSport string `json:"sub_sport"`
	// Kind groups sports by colour: run, walk, ride or other.
	Kind           string    `json:"kind"`
	StartTime      time.Time `json:"start_time"`
	DistanceMeters *float64  `json:"distance_m"`
	TimerSeconds   *float64  `json:"timer_seconds"`
	ElapsedSeconds *float64  `json:"elapsed_seconds"`
	AscentMeters   *float64  `json:"ascent_m"`
	AvgHeartRate   *int      `json:"avg_heart_rate"`
	MaxHeartRate   *int      `json:"max_heart_rate"`
	HasGPS         bool      `json:"has_gps"`

	file archives.FileRef
}

type summary struct {
	Sport          string   `json:"sport"`
	SubSport       string   `json:"sub_sport"`
	StartTime      string   `json:"start_time"`
	ElapsedSeconds *float64 `json:"elapsed_seconds"`
	TimerSeconds   *float64 `json:"timer_seconds"`
	DistanceMeters *float64 `json:"distance_m"`
	AscentMeters   *float64 `json:"ascent_m"`
	AvgHeartRate   *int     `json:"avg_heart_rate"`
	MaxHeartRate   *int     `json:"max_heart_rate"`
	HasGPS         bool     `json:"has_gps"`
}

// latest is the latest revision of each of a person's activity files from
// the sources that isn't deleted and whose file could be read, newest first.
// Its %s narrows the files by when they were recorded.
const latest = `
select external_id, payload from (
	select distinct on (external_id) external_id, deleted, payload, recorded_at
	from raw_records
	where user_id = ? and source in (?) and kind = 'activity_file'%s
	order by external_id, revision desc
) latest
where not deleted and recorded_at is not null and payload->'summary' is not null
order by recorded_at desc limit ?`

type row struct {
	ExternalID string                   `json:"external_id"`
	Payload    db.JSON[json.RawMessage] `json:"payload"`
}

// Recent is the person's latest activities from the sources, newest first.
func Recent(ctx context.Context, userID int64, sources []string, limit int) ([]Activity, error) {
	if len(sources) == 0 {
		return []Activity{}, nil
	}
	rows, err := db.Select[row](ctx, fmt.Sprintf(latest, ""), userID, db.In(sources), limit)
	if err != nil {
		return nil, err
	}
	return named(ctx, userID, rows)
}

// Between is the person's activities from the sources that started in a span
// of time, newest first, up to the limit.
func Between(ctx context.Context, userID int64, sources []string, from, to time.Time, limit int) ([]Activity, error) {
	if len(sources) == 0 {
		return []Activity{}, nil
	}
	rows, err := db.Select[row](ctx, fmt.Sprintf(latest, " and recorded_at >= ? and recorded_at < ?"),
		userID, db.In(sources), from, to, limit)
	if err != nil {
		return nil, err
	}
	return named(ctx, userID, rows)
}

// named reads the rows and names each activity: by the Strava archive's
// list when a row of it holds the file, else by the file's name.
func named(ctx context.Context, userID int64, rows []row) ([]Activity, error) {
	out := make([]Activity, 0, len(rows))
	sums := make([]string, 0, len(rows))
	for _, r := range rows {
		var payload struct {
			File    archives.FileRef `json:"file"`
			Summary summary          `json:"summary"`
		}
		if err := json.Unmarshal(r.Payload.V, &payload); err != nil {
			return nil, err
		}
		s := payload.Summary
		start, err := time.Parse(time.RFC3339, s.StartTime)
		if err != nil {
			continue
		}
		a := Activity{
			ID:             r.ExternalID,
			Name:           nameOfFile(payload.File.Name),
			Sport:          s.Sport,
			SubSport:       s.SubSport,
			Kind:           kindOf(s.Sport),
			StartTime:      start,
			DistanceMeters: s.DistanceMeters,
			TimerSeconds:   s.TimerSeconds,
			ElapsedSeconds: s.ElapsedSeconds,
			AscentMeters:   s.AscentMeters,
			AvgHeartRate:   s.AvgHeartRate,
			MaxHeartRate:   s.MaxHeartRate,
			HasGPS:         s.HasGPS,
			file:           payload.File,
		}
		out = append(out, a)
		sums = append(sums, r.ExternalID)
	}
	if len(sums) == 0 {
		return out, nil
	}

	names, err := db.Select[struct {
		File string `json:"file"`
		Name string `json:"name"`
	}](ctx, `
		select file, name from (
			select distinct on (external_id) deleted,
				payload->'file'->>'sha256' as file, payload->>'Activity Name' as name
			from raw_records
			where user_id = ? and source = 'strava' and kind = 'activity'
			order by external_id, revision desc
		) latest
		where not deleted and file in (?) and coalesce(name, '') <> ''`, userID, db.In(sums))
	if err != nil {
		return nil, err
	}
	byFile := map[string]string{}
	for _, n := range names {
		byFile[n.File] = n.Name
	}
	for i := range out {
		if name, ok := byFile[out[i].ID]; ok {
			out[i].Name = name
		}
	}
	return out, nil
}

// timedName is a file named by when its activity started and how long it
// took, then what it was, as Google Fit names its files.
var timedName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T.*_PT[^_]+_(.+)$`)

// nameOfFile is a name for an activity known only by its file's name:
// without the extension, with underscores as spaces, and without the times a
// name starts with.
func nameOfFile(name string) string {
	name = strings.TrimSuffix(name, path.Ext(name))
	if what := timedName.FindStringSubmatch(name); what != nil {
		name = what[1]
	}
	name = strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
	if name == "" {
		return "Activity"
	}
	return name
}

// kindOf groups a FIT, GPX or TCX sport name.
func kindOf(sport string) string {
	switch s := strings.ToLower(sport); {
	case strings.Contains(s, "run"):
		return "run"
	case strings.Contains(s, "walk"), strings.Contains(s, "hik"):
		return "walk"
	case strings.Contains(s, "cycl"), strings.Contains(s, "bik"), strings.Contains(s, "rid"):
		return "ride"
	}
	return "other"
}

// trackVersion names the shape of cached tracks; a change to Track bumps it,
// so old ones are drawn again.
const trackVersion = 1

func trackPath(userID int64, sum string) string {
	return fmt.Sprintf("derived/tracks/v%d/%d/%s/%s.json", trackVersion, userID, sum[:2], sum)
}

// Track is the activity's track. It's drawn from the original file once and
// kept on the default disk beside it; a file it can't draw keeps an empty
// track, so it isn't read again. Without the original it's empty.
func Track(ctx context.Context, userID int64, a Activity) (*archives.Track, error) {
	cached := trackPath(userID, a.ID)
	missing, err := storage.Missing(ctx, cached)
	if err != nil {
		return nil, err
	}
	if !missing {
		return storage.JSON[*archives.Track](ctx, cached)
	}

	track := &archives.Track{}
	stored := archives.RawFilePath(userID, a.ID)
	if missing, err := storage.Missing(ctx, stored); err != nil || missing {
		return track, err
	}
	original, err := storage.Get(ctx, stored)
	if err != nil {
		return nil, err
	}
	if drawn, err := archives.ReadTrack(a.file.Format, original); err == nil {
		track = drawn
	}
	data, err := json.Marshal(track)
	if err != nil {
		return nil, err
	}
	return track, storage.Put(ctx, cached, data)
}
