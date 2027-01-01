package measures

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
)

// Types of session.
const (
	Sleep   = "sleep"
	Workout = "workout"
)

type kindKey struct{ source, kind string }

// sessionKinds are the kinds whose records are each a sleep or a workout.
var sessionKinds = map[kindKey]struct {
	sessionType string
	read        func(json.RawMessage) *Session
}{
	{googleHealth, "sleep"}:                  {Sleep, googleSleep},
	{googleTakeout, "health.user_sleeps"}:    {Sleep, takeoutSleep},
	{healthConnect, "sleep_session"}:         {Sleep, phoneSleep},
	{"strava", "activity_file"}:              {Workout, activityFile},
	{googleTakeout, "activity_file"}:         {Workout, activityFile},
	{googleHealth, "exercise"}:               {Workout, googleExercise},
	{googleTakeout, "health.user_exercises"}: {Workout, takeoutExercise},
	{healthConnect, "exercise_session"}:      {Workout, phoneExercise},
	{googleTakeout, fitSessions}:             {Workout, fitSession},
}

// fitSessions is the kind of Google Fit's sessions in a Takeout.
const fitSessions = "fit.session"

const takeoutStages = "health.user_sleep_stages"

// partOf is the kinds whose records are parts of another kind's sessions.
var partOf = map[kindKey]string{
	{googleTakeout, takeoutStages}: "health.user_sleeps",
}

// Details is the summary numbers a source holds of a sleep or workout. One
// it doesn't hold is nil.
type Details struct {
	Sport          string   `json:"sport,omitempty"`
	SubSport       string   `json:"sub_sport,omitempty"`
	Title          string   `json:"title,omitempty"`
	DistanceMeters *float64 `json:"distance_m,omitempty"`
	MovingSeconds  *float64 `json:"moving_s,omitempty"`
	AscentMeters   *float64 `json:"ascent_m,omitempty"`
	AvgHeartRate   *float64 `json:"avg_heart_rate,omitempty"`
	MaxHeartRate   *float64 `json:"max_heart_rate,omitempty"`
	EnergyKcal     *float64 `json:"energy_kcal,omitempty"`
	Steps          *float64 `json:"steps,omitempty"`
	HasGPS         bool     `json:"has_gps,omitempty"`
	FileName       string   `json:"file_name,omitempty"`
	FileFormat     string   `json:"file_format,omitempty"`

	// SleepID joins a sleep to its stages kept as records of their own.
	SleepID       string             `json:"sleep_id,omitempty"`
	AsleepMinutes *float64           `json:"asleep_min,omitempty"`
	StageMinutes  map[string]float64 `json:"stage_min,omitempty"`
}

// Session is one source's record of a sleep or a workout.
type Session struct {
	Type       string
	Source     string
	Kind       string
	ExternalID string
	// RecordID is the id of the raw record it was read from.
	RecordID   int64
	RecordedAt time.Time
	Start      time.Time
	End        time.Time
	// UTCOffset is the seconds east of UTC it was lived at, when known.
	UTCOffset *int
	Origin    string
	// FitTimes says the start and end are a Google Fit session's, and not its
	// own file's.
	FitTimes bool
	Details
}

// Staged says whether the sleep holds stages rather than one block of sleep.
func (s Session) Staged() bool {
	return s.StageMinutes["deep"] > 0 || s.StageMinutes["rem"] > 0 || s.StageMinutes["light"] > 0
}

// number reads a JSON number, or one in a string, as sources send both.
type number struct{ v *float64 }

func (n *number) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(strings.Trim(string(data), `"`))
	if v, err := strconv.ParseFloat(text, 64); err == nil {
		n.v = &v
	}
	return nil
}

func (n number) times(factor float64) *float64 {
	if n.v == nil {
		return nil
	}
	v := *n.v * factor
	return &v
}

// positive leaves out a zero, which some sources write for no value.
func (n number) positive() *float64 {
	if n.v == nil || *n.v <= 0 {
		return nil
	}
	return n.v
}

// moment reads a time, or a missing one as zero.
func moment(text string) time.Time {
	at, _ := time.Parse(time.RFC3339Nano, text)
	return at
}

// offsetSeconds reads "+05:30" or "19800s".
func offsetSeconds(text string) *int {
	if seconds, ok := strings.CutSuffix(text, "s"); ok {
		if v, err := strconv.Atoi(seconds); err == nil {
			return &v
		}
		return nil
	}
	if text == "Z" {
		return new(int)
	}
	at, err := time.Parse("-07:00", text)
	if err != nil {
		return nil
	}
	_, offset := at.Zone()
	return &offset
}

// stageOf is one word for a stage, for the words sources use.
func stageOf(name string) string {
	name = strings.ToLower(name)
	switch {
	case strings.Contains(name, "awake"), strings.Contains(name, "wake"), strings.Contains(name, "out_of_bed"), strings.Contains(name, "restless"):
		return "awake"
	case strings.Contains(name, "rem"):
		return "rem"
	case strings.Contains(name, "deep"):
		return "deep"
	case strings.Contains(name, "light"):
		return "light"
	case strings.Contains(name, "sleep"):
		return "asleep"
	}
	return name
}

// minutesOf sums the time in each stage.
func minutesOf(stages []Stage) map[string]float64 {
	if len(stages) == 0 {
		return nil
	}
	out := map[string]float64{}
	for _, s := range stages {
		out[s.Stage] += s.End.Sub(s.Start).Minutes()
	}
	return out
}

type googleSource struct {
	Device struct {
		DisplayName string `json:"displayName"`
	} `json:"device"`
	Application struct {
		PackageName string `json:"packageName"`
	} `json:"application"`
	Platform string `json:"platform"`
}

func (s googleSource) origin() string {
	return cmp.Or(s.Device.DisplayName, s.Application.PackageName, s.Platform)
}

type googleInterval struct {
	StartTime      string `json:"startTime"`
	EndTime        string `json:"endTime"`
	StartUTCOffset string `json:"startUtcOffset"`
	EndUTCOffset   string `json:"endUtcOffset"`
}

func (i googleInterval) session() *Session {
	return &Session{Start: moment(i.StartTime), End: moment(i.EndTime), UTCOffset: offsetSeconds(cmp.Or(i.EndUTCOffset, i.StartUTCOffset))}
}

func googleSleep(payload json.RawMessage) *Session {
	var p struct {
		Sleep struct {
			Interval googleInterval `json:"interval"`
			Summary  struct {
				MinutesAsleep number `json:"minutesAsleep"`
				Stages        []struct {
					Type    string `json:"type"`
					Minutes number `json:"minutes"`
				} `json:"stagesSummary"`
			} `json:"summary"`
		} `json:"sleep"`
		DataSource googleSource `json:"dataSource"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return nil
	}
	s := p.Sleep.Interval.session()
	s.Origin = p.DataSource.origin()
	s.AsleepMinutes = p.Sleep.Summary.MinutesAsleep.v
	for _, stage := range p.Sleep.Summary.Stages {
		if stage.Minutes.v != nil {
			if s.StageMinutes == nil {
				s.StageMinutes = map[string]float64{}
			}
			s.StageMinutes[stageOf(stage.Type)] += *stage.Minutes.v
		}
	}
	return s
}

func takeoutSleep(payload json.RawMessage) *Session {
	var p struct {
		ID     string `json:"sleep_id"`
		Start  string `json:"sleep_start"`
		End    string `json:"sleep_end"`
		Offset string `json:"end_utc_offset"`
		Asleep number `json:"minutes_asleep"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return nil
	}
	return &Session{Start: moment(p.Start), End: moment(p.End), UTCOffset: offsetSeconds(p.Offset),
		Origin: "Google Health App", Details: Details{SleepID: p.ID, AsleepMinutes: p.Asleep.v}}
}

type phoneRecord struct {
	StartTime       string `json:"startTime"`
	EndTime         string `json:"endTime"`
	StartZoneOffset string `json:"startZoneOffset"`
	EndZoneOffset   string `json:"endZoneOffset"`
	Title           string `json:"title"`
	ExerciseType    string `json:"exerciseTypeName"`
	Metadata        struct {
		DataOrigin struct {
			PackageName string `json:"packageName"`
		} `json:"dataOrigin"`
	} `json:"metadata"`
}

func (p phoneRecord) session() *Session {
	return &Session{Start: moment(p.StartTime), End: moment(p.EndTime),
		UTCOffset: offsetSeconds(cmp.Or(p.EndZoneOffset, p.StartZoneOffset)), Origin: p.Metadata.DataOrigin.PackageName}
}

func phoneSleep(payload json.RawMessage) *Session {
	var p phoneRecord
	if json.Unmarshal(payload, &p) != nil {
		return nil
	}
	s := p.session()
	// Health Connect holds no sum of the time asleep, only the stages.
	if s.StageMinutes = minutesOf(phoneStages(payload)); s.StageMinutes != nil {
		var asleep float64
		for stage, minutes := range s.StageMinutes {
			if stage != "awake" {
				asleep += minutes
			}
		}
		s.AsleepMinutes = &asleep
	}
	return s
}

func phoneExercise(payload json.RawMessage) *Session {
	var p phoneRecord
	if json.Unmarshal(payload, &p) != nil {
		return nil
	}
	s := p.session()
	s.Sport, s.Title = p.ExerciseType, p.Title
	return s
}

func googleExercise(payload json.RawMessage) *Session {
	var p struct {
		Exercise struct {
			Interval    googleInterval `json:"interval"`
			DisplayName string         `json:"displayName"`
			Type        string         `json:"exerciseType"`
			Active      string         `json:"activeDuration"`
			Metrics     struct {
				Distance  number `json:"distanceMillimeters"`
				Elevation number `json:"elevationGainMillimeters"`
				HeartRate number `json:"averageHeartRateBeatsPerMinute"`
				Energy    number `json:"caloriesKcal"`
				Steps     number `json:"steps"`
			} `json:"metricsSummary"`
		} `json:"exercise"`
		DataSource googleSource `json:"dataSource"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return nil
	}
	s := p.Exercise.Interval.session()
	s.Origin = p.DataSource.origin()
	m := p.Exercise.Metrics
	s.Details = Details{Sport: strings.ToLower(p.Exercise.Type), Title: p.Exercise.DisplayName,
		DistanceMeters: m.Distance.times(0.001), AscentMeters: m.Elevation.times(0.001),
		AvgHeartRate: m.HeartRate.positive(), EnergyKcal: m.Energy.v, Steps: m.Steps.v}
	if active, err := time.ParseDuration(p.Exercise.Active); err == nil && active > 0 {
		seconds := active.Seconds()
		s.MovingSeconds = &seconds
	}
	return s
}

func takeoutExercise(payload json.RawMessage) *Session {
	var p struct {
		Start     string `json:"exercise_start"`
		End       string `json:"exercise_end"`
		Offset    string `json:"utc_offset"`
		Name      string `json:"activity_name"`
		Distance  number `json:"tracker_total_distance_mm"`
		Ascent    number `json:"tracker_total_altitude_mm"`
		HeartRate number `json:"tracker_avg_heart_rate"`
		Peak      number `json:"tracker_peak_heart_rate"`
		Energy    number `json:"tracker_total_calories"`
		Steps     number `json:"tracker_total_steps"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return nil
	}
	return &Session{Start: moment(p.Start), End: moment(p.End), UTCOffset: offsetSeconds(p.Offset),
		Origin: "Google Health App", Details: Details{
			Sport: strings.ToLower(p.Name), Title: p.Name, DistanceMeters: p.Distance.times(0.001),
			AscentMeters: p.Ascent.times(0.001), AvgHeartRate: p.HeartRate.positive(), MaxHeartRate: p.Peak.positive(),
			EnergyKcal: p.Energy.v, Steps: p.Steps.v,
		}}
}

// notWorkouts are the activities of Fit sessions that aren't exercise.
// https://developers.google.com/fit/rest/v1/reference/activity-types
var notWorkouts = []string{"sleep", "still", "in_vehicle", "tilting", "elevator", "escalator", "unknown"}

// fitSession reads a Google Fit workout. A session of sleep is left out: it
// holds no time asleep and no stages, only a start and an end.
func fitSession(payload json.RawMessage) *Session {
	var p struct {
		Activity    string `json:"fitnessActivity"`
		Start       string `json:"startTime"`
		End         string `json:"endTime"`
		Active      string `json:"duration"`
		Name        string `json:"name"`
		Application struct {
			PackageName string `json:"packageName"`
		} `json:"application"`
		Aggregate []struct {
			Metric string `json:"metricName"`
			Float  number `json:"floatValue"`
			Int    number `json:"intValue"`
		} `json:"aggregate"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return nil
	}
	// "sleep.light" is a sleep as "sleep" is.
	if activity, _, _ := strings.Cut(p.Activity, "."); slices.Contains(notWorkouts, activity) {
		return nil
	}
	s := &Session{Start: moment(p.Start), End: moment(p.End), Origin: p.Application.PackageName,
		Details: Details{Sport: p.Activity, Title: p.Name}}
	// The start and end hold the pauses too; the duration doesn't.
	if active, err := time.ParseDuration(p.Active); err == nil && active > 0 {
		seconds := active.Seconds()
		s.MovingSeconds = &seconds
	}
	for _, a := range p.Aggregate {
		value := cmp.Or(a.Float.v, a.Int.v)
		switch a.Metric {
		case "com.google.distance.delta":
			s.DistanceMeters = value
		case "com.google.calories.expended":
			s.EnergyKcal = value
		case "com.google.step_count.delta":
			s.Steps = value
		}
	}
	return s
}

// fitFileStart is the start of the Fit session an activity file is of, which
// Google Fit names the file by ("2024-03-01T06_00_00.000+00_00_PT30M_Running.tcx"),
// or zero for another file.
func (s Session) fitFileStart() time.Time {
	start, _, _ := strings.Cut(s.FileName, "_PT")
	return moment(strings.ReplaceAll(start, "_", ":"))
}

func activityFile(payload json.RawMessage) *Session {
	var p struct {
		File struct {
			Name   string `json:"name"`
			Format string `json:"format"`
		} `json:"file"`
		Summary *struct {
			Sport     string `json:"sport"`
			SubSport  string `json:"sub_sport"`
			Start     string `json:"start_time"`
			Elapsed   number `json:"elapsed_seconds"`
			Timer     number `json:"timer_seconds"`
			Distance  number `json:"distance_m"`
			Ascent    number `json:"ascent_m"`
			HeartRate number `json:"avg_heart_rate"`
			Peak      number `json:"max_heart_rate"`
			HasGPS    bool   `json:"has_gps"`
		} `json:"summary"`
	}
	if json.Unmarshal(payload, &p) != nil || p.Summary == nil {
		return nil
	}
	m := p.Summary
	s := &Session{Start: moment(m.Start), Origin: "activity file", Details: Details{
		Sport: m.Sport, SubSport: m.SubSport, DistanceMeters: m.Distance.v, MovingSeconds: m.Timer.v,
		AscentMeters: m.Ascent.v, AvgHeartRate: m.HeartRate.v, MaxHeartRate: m.Peak.v, HasGPS: m.HasGPS,
		FileName: p.File.Name, FileFormat: p.File.Format,
	}}
	s.End = s.Start
	if length := cmp.Or(m.Elapsed.v, m.Timer.v); length != nil {
		s.End = s.Start.Add(time.Duration(*length * float64(time.Second)))
	}
	return s
}

// readSessions reads the sleeps or workouts recorded on the days.
func readSessions(ctx context.Context, userID int64, k kindKey, days []string) error {
	as, ok := sessionKinds[k]
	if !ok {
		return nil
	}
	if _, err := db.Exec(ctx, `
		delete from recorded_sessions s using unnest(?::date[]) as d(day)
		where s.user_id = ? and s.source = ? and s.kind = ?
			and s.recorded_at >= (d.day::timestamp at time zone 'UTC')
			and s.recorded_at < ((d.day + 1)::timestamp at time zone 'UTC')`,
		days, userID, k.source, k.kind); err != nil {
		return err
	}
	rows, err := db.Select[struct {
		ID         int64
		ExternalID string
		RecordedAt time.Time
		Payload    db.JSON[json.RawMessage]
	}](ctx, `select r.id, r.external_id, r.recorded_at, r.payload from `+currentOn, days, userID, k.source, k.kind)
	if err != nil {
		return err
	}
	type stored struct {
		ExternalID string    `json:"external_id"`
		RecordID   int64     `json:"record_id"`
		RecordedAt time.Time `json:"recorded_at"`
		StartsAt   time.Time `json:"starts_at"`
		EndsAt     time.Time `json:"ends_at"`
		UTCOffset  *int      `json:"utc_offset"`
		Origin     string    `json:"origin"`
		Details    Details   `json:"details"`
	}
	var out []stored
	for _, row := range rows {
		s := as.read(row.Payload.V)
		if s == nil || s.Start.IsZero() || s.End.Before(s.Start) {
			continue
		}
		if s.SleepID != "" {
			stages, err := storedStages(ctx, userID, k.source, s.SleepID, s.Start, s.End)
			if err != nil {
				return err
			}
			s.StageMinutes = minutesOf(stages)
		}
		out = append(out, stored{row.ExternalID, row.ID, row.RecordedAt, s.Start, s.End, s.UTCOffset, s.Origin, s.Details})
	}
	if len(out) == 0 {
		return nil
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return err
	}
	// A record moved from another day may still be held as it was.
	_, err = db.Exec(ctx, `
		insert into recorded_sessions (user_id, type, source, kind, external_id, record_id, recorded_at, starts_at, ends_at, utc_offset, origin, details)
		select ?, ?, ?, ?, s.* from jsonb_to_recordset(?::jsonb) as s(external_id text, record_id bigint, recorded_at timestamptz,
			starts_at timestamptz, ends_at timestamptz, utc_offset int, origin text, details jsonb)
		on conflict (user_id, source, kind, external_id) do update set
			record_id = excluded.record_id, recorded_at = excluded.recorded_at, starts_at = excluded.starts_at,
			ends_at = excluded.ends_at, utc_offset = excluded.utc_offset, origin = excluded.origin, details = excluded.details`,
		userID, as.sessionType, k.source, k.kind, string(encoded))
	return err
}

// Stage is a stretch of a sleep.
type Stage struct {
	Start time.Time
	End   time.Time
	Stage string
}

type stageRow struct {
	Start string `json:"startTime"`
	End   string `json:"endTime"`
	Name  string `json:"stageName"`
	Type  string `json:"type"`
}

func stagesOf(rows []stageRow) []Stage {
	out := make([]Stage, 0, len(rows))
	for _, r := range rows {
		s := Stage{moment(r.Start), moment(r.End), stageOf(cmp.Or(r.Name, r.Type))}
		if !s.Start.IsZero() && s.End.After(s.Start) {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b Stage) int { return a.Start.Compare(b.Start) })
	return out
}

func phoneStages(payload json.RawMessage) []Stage {
	var p struct {
		Stages []stageRow `json:"stages"`
	}
	_ = json.Unmarshal(payload, &p)
	return stagesOf(p.Stages)
}

// storedStages is a sleep's stages kept as records of their own.
func storedStages(ctx context.Context, userID int64, source, sleepID string, start, end time.Time) ([]Stage, error) {
	rows, err := db.Select[struct {
		Start string
		End   string
		Type  string
	}](ctx, `
		select coalesce(payload ->> 'sleep_stage_start', '') as start, coalesce(payload ->> 'sleep_stage_end', '') as "end",
			coalesce(payload ->> 'sleep_stage_type', '') as type
		from raw_records r
		where user_id = ? and source = ? and kind = ? and recorded_at >= ? and recorded_at <= ?
			and not deleted and payload ->> 'sleep_id' = ? and `+IsLatest,
		userID, source, takeoutStages, start, end, sleepID)
	if err != nil {
		return nil, err
	}
	stages := make([]stageRow, 0, len(rows))
	for _, r := range rows {
		stages = append(stages, stageRow{Start: r.Start, End: r.End, Type: r.Type})
	}
	return stagesOf(stages), nil
}

// Stages is a sleep's stages, in order.
func Stages(ctx context.Context, userID int64, s Session) ([]Stage, error) {
	if s.SleepID != "" {
		return storedStages(ctx, userID, s.Source, s.SleepID, s.Start, s.End)
	}
	payload, err := db.SelectOne[db.JSON[json.RawMessage]](ctx, `
		select payload from raw_records where user_id = ? and id = ?`, userID, s.RecordID)
	if err != nil {
		return nil, err
	}
	if s.Source == googleHealth {
		var p struct {
			Sleep struct {
				Stages []stageRow `json:"stages"`
			} `json:"sleep"`
		}
		_ = json.Unmarshal(payload.V, &p)
		return stagesOf(p.Sleep.Stages), nil
	}
	return phoneStages(payload.V), nil
}

// Occasion is one sleep or workout: the preferred record of it, and the
// other sources' records of the same one.
type Occasion struct {
	Session
	Copies []Session
}

// Sessions is a person's sleeps or workouts with a moment in [from, to),
// newest first. Records of the same one are together, under the one that
// says the most about it.
func Sessions(ctx context.Context, userID int64, sessionType string, from, to time.Time) ([]Occasion, error) {
	// A day either side holds the whole of any that crosses an end, so what
	// is a copy of what doesn't depend on the range.
	first, last := from.AddDate(0, 0, -2), to.AddDate(0, 0, 1)
	sessions, err := recordedSessions(ctx, userID, sessionType, `starts_at >= ? and starts_at < ?`, first, last)
	if err != nil {
		return nil, err
	}
	if sessionType == Workout {
		if sessions, err = withFitTimes(ctx, userID, sessions, first, last); err != nil {
			return nil, err
		}
	}
	out := make([]Occasion, 0, len(sessions))
	for _, o := range link(sessions) {
		if o.End.After(from) && o.Start.Before(to) || o.Start.Equal(from) {
			out = append(out, o)
		}
	}
	return out, nil
}

// recordedSessions is a person's records of sleeps or workouts that a
// condition holds for, newest first.
func recordedSessions(ctx context.Context, userID int64, sessionType, where string, args ...any) ([]Session, error) {
	rows, err := db.Select[struct {
		Source     string
		Kind       string
		ExternalID string
		RecordID   int64
		RecordedAt time.Time
		StartsAt   time.Time
		EndsAt     time.Time
		UtcOffset  *int
		Origin     string
		Details    db.JSON[Details]
	}](ctx, `
		select source, kind, external_id, record_id, recorded_at, starts_at, ends_at, utc_offset, origin, details
		from recorded_sessions
		where user_id = ? and type = ? and `+where+`
		order by starts_at desc, id`,
		append([]any{userID, sessionType}, args...)...)
	if err != nil {
		return nil, err
	}
	sessions := make([]Session, 0, len(rows))
	for _, r := range rows {
		sessions = append(sessions, Session{Type: sessionType, Source: r.Source, Kind: r.Kind, ExternalID: r.ExternalID,
			RecordID: r.RecordID, RecordedAt: r.RecordedAt, Start: r.StartsAt, End: r.EndsAt, UTCOffset: r.UtcOffset,
			Origin: r.Origin, Details: r.Details.V})
	}
	return sessions, nil
}

// withFitTimes gives each Google Fit file the start and end of the session
// it's of, since its track may begin long before. The workouts are all those
// that start in [first, last), and are again once the files have their times.
func withFitTimes(ctx context.Context, userID int64, workouts []Session, first, last time.Time) ([]Session, error) {
	outside := func(at time.Time) bool { return at.Before(first) || !at.Before(last) }
	// The files of sessions in the range whose tracks begin outside it. A
	// name has the date where the session was, within a day of UTC's.
	files, err := recordedSessions(ctx, userID, Workout, `source = ? and kind = 'activity_file' and not (starts_at >= ? and starts_at < ?)
		and details ->> 'file_name' like '____-__-__T%' and left(details ->> 'file_name', 10) collate "C" between ? and ?`,
		googleTakeout, first, last, first.UTC().AddDate(0, 0, -1).Format(time.DateOnly), last.UTC().AddDate(0, 0, 1).Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	workouts = append(workouts, files...)

	isFile := func(s Session) bool {
		return s.Source == googleTakeout && s.Kind == "activity_file" && !s.fitFileStart().IsZero()
	}
	// The sessions outside the range whose files' tracks begin in it.
	var starts []time.Time
	for _, s := range workouts {
		if at := s.fitFileStart(); isFile(s) && outside(at) {
			starts = append(starts, at)
		}
	}
	sessions := workouts
	if len(starts) > 0 {
		others, err := recordedSessions(ctx, userID, Workout, `source = ? and kind = ? and date_trunc('milliseconds', starts_at) = any(?::timestamptz[])`,
			googleTakeout, fitSessions, starts)
		if err != nil {
			return nil, err
		}
		sessions = slices.Concat(workouts, others)
	}
	// The longest of those that start together.
	started := map[int64]Session{}
	for _, s := range sessions {
		if at := s.Start.UnixMilli(); s.Kind == fitSessions && !s.End.Before(started[at].End) {
			started[at] = s
		}
	}
	for i, s := range workouts {
		if of, ok := started[s.fitFileStart().UnixMilli()]; ok && isFile(s) {
			workouts[i].Start, workouts[i].End, workouts[i].FitTimes = of.Start, of.End, true
		}
	}
	return slices.DeleteFunc(workouts, func(s Session) bool { return outside(s.Start) }), nil
}

// FitFileStart is the start of the Fit session that the activity file in a
// record's payload is of, or zero for another record.
func FitFileStart(payload json.RawMessage) time.Time {
	if s := activityFile(payload); s != nil {
		return s.fitFileStart()
	}
	return time.Time{}
}

// Newest is the person's latest n sleeps or workouts that began before a
// time and that keep holds for, newest first.
func Newest(ctx context.Context, userID int64, sessionType string, before time.Time, n int, keep func(Occasion) bool) ([]Occasion, error) {
	latest, err := db.SelectOne[*time.Time](ctx, `
		select max(starts_at) from recorded_sessions where user_id = ? and type = ? and starts_at < ?`,
		userID, sessionType, before)
	if err != nil || latest == nil {
		return nil, err
	}
	var out []Occasion
	for _, days := range []int{45, 500, 100000} {
		all, err := Sessions(ctx, userID, sessionType, latest.AddDate(0, 0, -days), before)
		if err != nil {
			return nil, err
		}
		out = out[:0]
		for _, o := range all {
			if o.Start.Before(before) && (keep == nil || keep(o)) {
				out = append(out, o)
			}
		}
		if len(out) >= n {
			return out[:n], nil
		}
	}
	return out, nil
}

// rank orders records of the same sleep or workout by how much they say.
func rank(s Session) int {
	fitbit := strings.Contains(strings.ToLower(s.Origin), "fitbit") || s.Kind == "health.user_exercises"
	source := map[string]int{googleHealth: 0, googleTakeout: 1, healthConnect: 2}[s.Source]
	switch {
	case s.Type == Sleep && s.Staged(), s.Kind == "activity_file":
		return source
	case s.Type == Sleep, fitbit:
		return 10 + source
	}
	return 20 + source
}

// link puts records of the same sleep or workout together, under the
// preferred one. A workout is a copy of the one it shares most time with, at
// least half of the longer of the two: a walk within a long activity is its
// own. A person sleeps once at a time, so a sleep is a copy when the ones
// kept cover half of it between them, as when one source holds a night in two
// parts; it goes under the one it shares most time with. A Fit session is a
// copy of its own file whatever they share, since the file's track may begin
// long before the session.
func link(sessions []Session) []Occasion {
	order := slices.Clone(sessions)
	slices.SortStableFunc(order, func(a, b Session) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.End.Sub(b.Start), a.End.Sub(a.Start)), cmp.Compare(a.RecordID, b.RecordID))
	})
	var out []Occasion
	day := func(at time.Time) int64 { return at.Unix() / 86400 }
	// Which of them started on each day, so each is compared with few.
	started := map[int64][]int{}
	// Which of them holds the file of the Fit session that started then.
	files := map[int64]int{}
	for _, s := range order {
		var near []int
		for d := day(s.Start) - 1; d <= max(day(s.Start)+1, day(s.End)); d++ {
			near = append(near, started[d]...)
		}
		best, most := -1, 0.0
		if of, ok := files[s.Start.UnixMilli()]; ok && s.Kind == fitSessions {
			best = of
		} else if s.Type != Sleep || covered(s, out, near) >= 0.5 {
			for _, i := range near {
				shared := overlap(out[i].Session, s)
				if s.Type == Sleep {
					shared = within(s, out[i].Session)
				}
				if shared > most && (s.Type == Sleep || shared >= 0.5) {
					best, most = i, shared
				}
			}
		}
		if best < 0 {
			best = len(out)
			started[day(s.Start)] = append(started[day(s.Start)], best)
			out = append(out, Occasion{Session: s})
		} else {
			out[best].Copies = append(out[best].Copies, s)
		}
		if at := s.fitFileStart(); !at.IsZero() {
			files[at.UnixMilli()] = best
		}
	}
	for i := range out {
		out[i].leadWithDistance()
	}
	slices.SortStableFunc(out, func(a, b Occasion) int { return b.Start.Compare(a.Start) })
	return out
}

// leadWithDistance puts a copy that has a distance before a workout that has
// none, unless the copy lacks something else the workout has. Its numbers
// are then all of the one record.
func (o *Occasion) leadWithDistance() {
	has := func(v *float64) bool { return v != nil && *v > 0 }
	if o.Type != Workout || has(o.DistanceMeters) || o.FileName != "" {
		return
	}
	numbers := func(s Session) []*float64 {
		return []*float64{s.MovingSeconds, s.AscentMeters, s.AvgHeartRate, s.MaxHeartRate, s.EnergyKcal, s.Steps}
	}
	for i, c := range o.Copies {
		held := numbers(c)
		loses := slices.ContainsFunc(numbers(o.Session), func(v *float64) bool {
			lost := has(v) && !has(held[0])
			held = held[1:]
			return lost
		})
		if has(c.DistanceMeters) && !loses {
			o.Copies = slices.Insert(slices.Delete(o.Copies, i, i+1), 0, o.Session)
			o.Session = c
			return
		}
	}
}

// within is the part of a session that another covers.
func within(s, other Session) float64 {
	return covered(s, []Occasion{{Session: other}}, []int{0})
}

// covered is the part of a session that the chosen occasions cover together.
func covered(s Session, all []Occasion, chosen []int) float64 {
	spans := make([]Session, 0, len(chosen))
	for _, i := range chosen {
		if o := all[i].Session; !o.Start.After(s.End) && !o.End.Before(s.Start) {
			spans = append(spans, o)
		}
	}
	length := s.End.Sub(s.Start)
	if length <= 0 {
		return float64(min(len(spans), 1))
	}
	slices.SortFunc(spans, func(a, b Session) int { return a.Start.Compare(b.Start) })
	var shared time.Duration
	at := s.Start
	for _, o := range spans {
		start, end := at, s.End
		if o.Start.After(start) {
			start = o.Start
		}
		if o.End.Before(end) {
			end = o.End
		}
		if end.After(start) {
			shared, at = shared+end.Sub(start), end
		}
	}
	return float64(shared) / float64(length)
}

// overlap is the part of the longer of two sessions that both cover.
func overlap(a, b Session) float64 {
	start, end := a.Start, a.End
	if b.Start.After(start) {
		start = b.Start
	}
	if b.End.Before(end) {
		end = b.End
	}
	longer := max(a.End.Sub(a.Start), b.End.Sub(b.Start))
	if longer == 0 {
		if a.Start.Equal(b.Start) {
			return 1
		}
		return 0
	}
	return max(0, float64(end.Sub(start))/float64(longer))
}

// SessionType is what a source's kind holds records of: Sleep, Workout or
// neither.
func SessionType(source, kind string) string {
	return sessionKinds[kindKey{source, kind}].sessionType
}
