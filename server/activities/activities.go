// Package activities is a person's activities as pages show them: each named,
// and with the track of its original file when there is one.
package activities

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"

	"app/archives"
	"app/measures"
)

// Activity is one recorded activity. A value its source doesn't hold is nil.
type Activity struct {
	// ID is its record's id at the source: the SHA-256 of an original file.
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
	AvgHeartRate   *float64  `json:"avg_heart_rate"`
	MaxHeartRate   *float64  `json:"max_heart_rate"`
	HasGPS         bool      `json:"has_gps"`

	// format is its original file's, or empty without one.
	format string
	// from and to are its start and end when they aren't its file's own.
	from, to time.Time
}

// Recent is the person's latest activities, newest first: one of each,
// however many sources recorded it, by its original file when there is one.
func Recent(ctx context.Context, userID int64, limit int) ([]Activity, error) {
	recent, err := measures.Newest(ctx, userID, measures.Workout, date.Now(ctx).AddDate(0, 0, 1), limit, nil)
	if err != nil {
		return nil, err
	}
	sessions := make([]measures.Session, len(recent))
	for i, o := range recent {
		sessions[i] = o.Session
	}
	names, err := Names(ctx, userID, sessions)
	if err != nil {
		return nil, err
	}
	out := make([]Activity, len(sessions))
	for i, s := range sessions {
		elapsed := s.End.Sub(s.Start).Seconds()
		out[i] = Activity{
			ID: s.ExternalID, Name: names[i], Sport: s.Sport, SubSport: s.SubSport, Kind: measures.SportGroup(s.Sport),
			StartTime: s.Start, DistanceMeters: s.DistanceMeters, TimerSeconds: s.MovingSeconds, ElapsedSeconds: &elapsed,
			AscentMeters: s.AscentMeters, AvgHeartRate: s.AvgHeartRate, MaxHeartRate: s.MaxHeartRate, HasGPS: s.HasGPS,
			format: s.FileFormat,
		}
		if s.FitTimes {
			out[i].from, out[i].to = s.Start, s.End
		}
	}
	return out, nil
}

// Names names each workout: by the Strava archive's list when that holds its
// file, else by its file's name, its source's title or its sport.
func Names(ctx context.Context, userID int64, sessions []measures.Session) ([]string, error) {
	out := make([]string, len(sessions))
	var sums []string
	for i, s := range sessions {
		switch {
		case s.FileName != "":
			out[i] = nameOfFile(s.FileName)
			sums = append(sums, s.ExternalID)
		case s.Title != "":
			out[i] = s.Title
		case s.Sport != "":
			out[i] = sentence(s.Sport)
		default:
			out[i] = "Activity"
		}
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
	for i, s := range sessions {
		if name, ok := byFile[s.ExternalID]; ok && s.FileName != "" {
			out[i] = name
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

// trackVersion names the shape of cached tracks; a change to Track bumps it,
// so old ones are drawn again.
const trackVersion = 1

// trackPath is where the activity's track is cached. One drawn for times other
// than its file's own is named by them, since those may change.
func trackPath(userID int64, a Activity) string {
	name := a.ID
	if !a.from.IsZero() {
		name += fmt.Sprintf("-%d-%d", a.from.UnixMicro(), a.to.UnixMicro())
	}
	return fmt.Sprintf("derived/tracks/v%d/%d/%s/%s.json", trackVersion, userID, a.ID[:2], name)
}

// Track is the activity's track, its series over the activity's own time. It's
// drawn from the original file once for those times and kept on the default
// disk beside it; a file it can't draw keeps an empty track, so it isn't read
// again. Without the original it's empty.
func Track(ctx context.Context, userID int64, a Activity) (*archives.Track, error) {
	if a.format == "" {
		return &archives.Track{}, nil
	}
	cached := trackPath(userID, a)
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
	if drawn, err := archives.ReadTrack(a.format, original, a.from, a.to); err == nil {
		track = drawn
	}
	data, err := json.Marshal(track)
	if err != nil {
		return nil, err
	}
	return track, storage.Put(ctx, cached, data)
}

// sentence is a source's word for a sport as a name: "Strength training".
func sentence(sport string) string {
	words := strings.ToLower(strings.NewReplacer("_", " ", ".", " ").Replace(sport))
	return strings.ToUpper(words[:1]) + words[1:]
}

// mostSlices is the most slices of an activity its heart rate is averaged
// over, none shorter than a minute.
const mostSlices = 120

// HeartRate is the heart rate the person's devices recorded during an
// activity whose own record holds none, averaged over equal slices of its
// time. A slice without readings takes its neighbour's.
func HeartRate(ctx context.Context, userID int64, a Activity) ([]float64, error) {
	if a.ElapsedSeconds == nil || *a.ElapsedSeconds < 120 {
		return nil, nil
	}
	length := time.Duration(*a.ElapsedSeconds * float64(time.Second))
	slices := min(mostSlices, int(length/time.Minute))
	bounds := make([]time.Time, slices+1)
	for i := range bounds {
		bounds[i] = a.StartTime.UTC().Add(length * time.Duration(i) / time.Duration(slices))
	}
	totals, err := measures.Between(ctx, userID, measures.Find("heart_rate"), bounds, measures.Only{}, true)
	if err != nil {
		return nil, err
	}
	out := make([]float64, 0, slices)
	before := 0
	for _, all := range totals {
		switch {
		case len(all) > 0:
			v := all[0].Value(measures.Avg)
			for ; before > 0; before-- {
				out = append(out, v)
			}
			out = append(out, v)
		case len(out) > 0:
			out = append(out, out[len(out)-1])
		default:
			before++
		}
	}
	return out, nil
}
