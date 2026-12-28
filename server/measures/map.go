// Package measures reads a person's records as measures that mean the same
// whichever source sent them: steps, heart rate, sleep and others, each in
// one unit. It keeps what it reads in tables of its own, all worked out from
// raw_records, which stays the source of truth: how many records each day
// holds, totals over 15 minutes, and sleeps and workouts. They hold stored
// values and plain aggregates of them, and no scores.
package measures

import (
	"fmt"
	"strings"
)

// Version is the version of the map and of what's read by it. Changing
// either bumps it, and every person's records are then read again.
const Version = 2

// Aggregates of a measure's values.
const (
	Sum = "sum"
	Avg = "avg"
	Min = "min"
	Max = "max"
)

// Measure is one thing sources record, in one unit.
type Measure struct {
	Name string
	Unit string
	// Aggregate is what a day's value is: the sum of what it counted, or the
	// mean of its readings.
	Aggregate string
	// Readings are the kinds that hold it. A day that several of them hold
	// is read from one: the first ranked, then the one with the most.
	Readings []Reading
}

// Reading is where a source's kind holds a measure.
type Reading struct {
	Source string
	Kind   string
	// Path is the SQL/JSON path of its values, and Factor what they are
	// multiplied by to be in the measure's unit.
	Path   string
	Factor float64
	// Origins are the fields that may name the device or app that recorded
	// it, the first held one naming it. Origin names it when none does.
	Origins [][]string
	Origin  string
	// Civil kinds hold a value of a date, kept at midnight UTC of the date
	// whatever the timezone it was lived in.
	Civil bool
	// Rank orders the kinds of a measure that hold the same thing worked
	// out differently, such as a night's own average and its readings.
	Rank int
	// Samples is the path of the readings within a record that holds many,
	// each with its Time field. Path is then a value's path in a record, and
	// Value its field in a sample.
	Samples, Time, Value string
	// Blank is a number the source stores where it has no reading, which
	// isn't a value. Zero is none.
	Blank float64
}

const (
	healthConnect = "health_connect"
	googleHealth  = "google_health"
	googleTakeout = "google-takeout"
)

var (
	packageName = [][]string{{"metadata", "dataOrigin", "packageName"}}
	platform    = [][]string{
		{"dataSource", "device", "displayName"}, {"dataSource", "application", "packageName"}, {"dataSource", "platform"},
	}
	dataSource = [][]string{{"data source"}}
	fitStream  = [][]string{{"dataSource"}}
)

func phone(kind, path string) Reading {
	return Reading{Source: healthConnect, Kind: kind, Path: path, Factor: 1, Origins: packageName}
}

func google(kind, path string) Reading {
	return Reading{Source: googleHealth, Kind: kind, Path: path, Factor: 1, Origins: platform, Civil: strings.HasPrefix(kind, "daily_")}
}

func takeout(kind, field string) Reading {
	return Reading{Source: googleTakeout, Kind: "health." + kind, Path: `$."` + field + `"`, Factor: 1, Origins: dataSource, Civil: strings.HasPrefix(kind, "daily_")}
}

func (r Reading) times(factor float64) Reading {
	r.Factor = factor
	return r
}

func (r Reading) ranked(rank int) Reading {
	r.Rank = rank
	return r
}

func (r Reading) blankAt(value float64) Reading {
	r.Blank = value
	return r
}

// isValue is the SQL that holds for a number of the reading, before its
// factor, that isn't its blank.
func (r Reading) isValue(number string) string {
	if r.Blank == 0 {
		return "true"
	}
	return fmt.Sprintf("%s is distinct from %g", number, r.Blank)
}

func fitDay(field string) Reading {
	return Reading{Source: googleTakeout, Kind: "fit.daily_activity_metrics", Path: `$."` + field + `"`, Factor: 1, Origin: "Google Fit", Civil: true}
}

// Map is every measure and where the sources hold it.
var Map = []Measure{
	{Name: "steps", Unit: "steps", Aggregate: Sum, Readings: []Reading{
		phone("steps", "$.count"),
		google("steps", "$.steps.count"),
		takeout("steps", "steps"),
		fitDay("Step count"),
	}},
	{Name: "distance", Unit: "m", Aggregate: Sum, Readings: []Reading{
		phone("distance", "$.distance.meters"),
		google("distance", "$.distance.millimeters").times(0.001),
		takeout("distance", "distance"),
		fitDay("Distance (m)"),
	}},
	{Name: "active_energy", Unit: "kcal", Aggregate: Sum, Readings: []Reading{
		phone("active_calories_burned", "$.energy.kilocalories"),
		google("active_energy_burned", "$.activeEnergyBurned.kcal"),
		takeout("active_energy_burned", "Kilocalories"),
	}},
	{Name: "heart_rate", Unit: "bpm", Aggregate: Avg, Readings: []Reading{
		{Source: healthConnect, Kind: "heart_rate", Path: "$.samples[*].beatsPerMinute", Factor: 1, Origins: packageName,
			Samples: "$.samples[*]", Time: "time", Value: "beatsPerMinute"},
		google("heart_rate", "$.heartRate.beatsPerMinute"),
		takeout("heart_rate", "beats per minute"),
	}},
	{Name: "resting_heart_rate", Unit: "bpm", Aggregate: Avg, Readings: []Reading{
		google("daily_resting_heart_rate", "$.dailyRestingHeartRate.beatsPerMinute"),
		takeout("daily_resting_heart_rate", "beats per minute").ranked(1),
		phone("resting_heart_rate", "$.beatsPerMinute").ranked(2),
	}},
	{Name: "hrv", Unit: "ms", Aggregate: Avg, Readings: []Reading{
		google("daily_heart_rate_variability", "$.dailyHeartRateVariability.averageHeartRateVariabilityMilliseconds"),
		takeout("daily_heart_rate_variability", "average heart rate variability milliseconds").ranked(1),
		phone("heart_rate_variability_rmssd", "$.heartRateVariabilityMillis").ranked(2),
	}},
	{Name: "respiratory_rate", Unit: "breaths/min", Aggregate: Avg, Readings: []Reading{
		google("daily_respiratory_rate", "$.dailyRespiratoryRate.breathsPerMinute"),
		takeout("daily_respiratory_rate", "breaths per minute").ranked(1),
		phone("respiratory_rate", "$.rate").ranked(2),
	}},
	{Name: "spo2", Unit: "%", Aggregate: Avg, Readings: []Reading{
		google("daily_oxygen_saturation", "$.dailyOxygenSaturation.averagePercentage"),
		takeout("daily_oxygen_saturation", "average percentage").ranked(1),
		google("oxygen_saturation", "$.oxygenSaturation.percentage").ranked(2),
		// Fitbit stores 50 for a minute it couldn't read, and an export keeps
		// those minutes, where Google's API leaves them out.
		// https://developers.google.com/health/migration/api-specifications#oxygen-saturation-filtering
		takeout("oxygen_saturation", "oxygen saturation percentage").ranked(3).blankAt(50),
	}},
	{Name: "weight", Unit: "kg", Aggregate: Avg, Readings: []Reading{
		phone("weight", "$.weight.kilograms"),
		google("weight", "$.weight.weightGrams").times(0.001),
		takeout("weight", "weight grams").times(0.001),
		{Source: googleTakeout, Kind: "fit.weight", Path: "$.fitValue[*].value.fpVal", Factor: 1, Origins: fitStream, Rank: 1},
	}},
}

// Find is the measure of the name, or nil.
func Find(name string) *Measure {
	for i := range Map {
		if Map[i].Name == name {
			return &Map[i]
		}
	}
	return nil
}

// Civil says whether a kind's records are of dates rather than moments.
// Every source that sends such kinds says so in their names.
func Civil(kind string) bool {
	return strings.HasPrefix(strings.TrimPrefix(strings.TrimPrefix(kind, "health."), "fit."), "daily_")
}

// Read is a measure read from a kind.
type Read struct {
	Measure *Measure
	Reading Reading
}

// Of is the measures a source's kind holds.
func Of(source, kind string) []Read {
	var out []Read
	for i := range Map {
		for _, r := range Map[i].Readings {
			if r.Source == source && r.Kind == kind {
				out = append(out, Read{&Map[i], r})
			}
		}
	}
	return out
}

// mapped is the kinds that hold a measure, a sleep or a workout.
func mapped() (sources, kinds []string) {
	add := func(source, kind string) {
		sources, kinds = append(sources, source), append(kinds, kind)
	}
	for _, m := range Map {
		for _, r := range m.Readings {
			add(r.Source, r.Kind)
		}
	}
	for key := range sessionKinds {
		add(key.source, key.kind)
	}
	return sources, kinds
}
