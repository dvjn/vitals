package archives

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/muktihari/fit/decoder"
	"github.com/muktihari/fit/profile/basetype"
	"github.com/muktihari/fit/profile/filedef"
	"github.com/muktihari/fit/profile/typedef"
)

// The formats of original activity files, by extension.
var activityFormats = map[string]string{".fit": "fit", ".gpx": "gpx", ".tcx": "tcx"}

// ActivityFile reports whether a file name is an original activity file's.
func ActivityFile(name string) bool { return activityFormat(name) != "" }

// activityFormat is the format of an original activity file by its name,
// plain or gzipped, or "" when the name isn't one.
func activityFormat(name string) string {
	return activityFormats[path.Ext(strings.TrimSuffix(strings.ToLower(name), ".gz"))]
}

// summary is what an activity file says about the activity it recorded. A
// value the file doesn't hold is left out.
type summary struct {
	Sport          string   `json:"sport,omitempty"`
	SubSport       string   `json:"sub_sport,omitempty"`
	StartTime      string   `json:"start_time,omitempty"`
	ElapsedSeconds *float64 `json:"elapsed_seconds,omitempty"`
	TimerSeconds   *float64 `json:"timer_seconds,omitempty"`
	DistanceMeters *float64 `json:"distance_m,omitempty"`
	AscentMeters   *float64 `json:"ascent_m,omitempty"`
	AvgHeartRate   *int     `json:"avg_heart_rate,omitempty"`
	MaxHeartRate   *int     `json:"max_heart_rate,omitempty"`
	Samples        int      `json:"samples"`
	HasGPS         bool     `json:"has_gps"`
	HasHeartRate   bool     `json:"has_heart_rate"`
	Manufacturer   string   `json:"manufacturer,omitempty"`
	Product        *int     `json:"product,omitempty"`

	start time.Time
}

func (s *summary) startAt(t time.Time) {
	if !t.IsZero() && (s.start.IsZero() || t.Before(s.start)) {
		s.start = t
		s.StartTime = t.UTC().Format(time.RFC3339)
	}
}

// heartRates gathers heart-rate samples, for an average and maximum when the
// file doesn't state them.
type heartRates struct {
	sum, count, max int
}

func (h *heartRates) add(bpm int) {
	if bpm <= 0 || bpm >= 255 {
		return
	}
	h.sum += bpm
	h.count++
	h.max = max(h.max, bpm)
}

func (h *heartRates) fill(s *summary) {
	if h.count == 0 {
		return
	}
	s.HasHeartRate = true
	if s.AvgHeartRate == nil {
		s.AvgHeartRate = ptr(int(math.Round(float64(h.sum) / float64(h.count))))
	}
	if s.MaxHeartRate == nil {
		s.MaxHeartRate = ptr(h.max)
	}
}

// errNoActivity marks a file that isn't a readable activity.
var errNoActivity = errors.New("not a readable activity file")

// summarize reads an activity file of the format.
func summarize(format string, data []byte) (*summary, error) {
	switch format {
	case "fit":
		return summarizeFIT(data)
	case "gpx", "tcx":
		return summarizeXML(data)
	}
	return nil, errNoActivity
}

// summarizeFIT reads a FIT activity's sessions and records. Totals add up
// across sessions; the sport is the first session's.
func summarizeFIT(data []byte) (s *summary, err error) {
	defer func() {
		if recover() != nil {
			s, err = nil, errNoActivity
		}
	}()
	fit, err := decoder.New(bytes.NewReader(data)).Decode()
	if err != nil {
		return nil, errNoActivity
	}
	activity := filedef.NewActivity(fit.Messages...)
	if len(activity.Sessions) == 0 && len(activity.Records) == 0 {
		return nil, errNoActivity
	}

	s = &summary{Samples: len(activity.Records)}
	if m := activity.FileId.Manufacturer; m != typedef.ManufacturerInvalid {
		s.Manufacturer = m.String()
	}
	if p := activity.FileId.Product; p != basetype.Uint16Invalid {
		s.Product = ptr(int(p))
	}

	for i, session := range activity.Sessions {
		if i == 0 {
			if session.Sport != typedef.SportInvalid {
				s.Sport = session.Sport.String()
			}
			if session.SubSport != typedef.SubSportInvalid {
				s.SubSport = session.SubSport.String()
			}
		}
		s.startAt(session.StartTime)
		addTotal(&s.ElapsedSeconds, session.TotalElapsedTime != basetype.Uint32Invalid, session.TotalElapsedTimeScaled())
		addTotal(&s.TimerSeconds, session.TotalTimerTime != basetype.Uint32Invalid, session.TotalTimerTimeScaled())
		addTotal(&s.DistanceMeters, session.TotalDistance != basetype.Uint32Invalid, session.TotalDistanceScaled())
		addTotal(&s.AscentMeters, session.TotalAscent != basetype.Uint16Invalid, float64(session.TotalAscent))
		if session.AvgHeartRate != basetype.Uint8Invalid && session.AvgHeartRate > 0 && len(activity.Sessions) == 1 {
			s.AvgHeartRate = ptr(int(session.AvgHeartRate))
		}
		if session.MaxHeartRate != basetype.Uint8Invalid && session.MaxHeartRate > 0 {
			s.MaxHeartRate = ptr(max(deref(s.MaxHeartRate), int(session.MaxHeartRate)))
		}
	}

	var hr heartRates
	var first, last time.Time
	for _, record := range activity.Records {
		if record.PositionLat != basetype.Sint32Invalid && record.PositionLong != basetype.Sint32Invalid {
			s.HasGPS = true
		}
		if record.HeartRate != basetype.Uint8Invalid {
			hr.add(int(record.HeartRate))
		}
		if !record.Timestamp.IsZero() {
			if first.IsZero() {
				first = record.Timestamp
			}
			last = record.Timestamp
		}
	}
	hr.fill(s)
	if s.start.IsZero() {
		s.startAt(first)
	}
	if s.ElapsedSeconds == nil && !first.IsZero() {
		s.ElapsedSeconds = ptr(last.Sub(first).Seconds())
	}
	if s.start.IsZero() {
		s.startAt(activity.FileId.TimeCreated)
	}
	return s, nil
}

func addTotal(total **float64, valid bool, value float64) {
	if !valid || math.IsNaN(value) {
		return
	}
	*total = ptr(deref(*total) + value)
}

// summarizeXML reads a GPX track or a TCX activity. A TCX's laps give the
// timer time and distance; otherwise the distance runs along the track's
// points.
func summarizeXML(data []byte) (*summary, error) {
	s := &summary{}
	var (
		hr                heartRates
		stack             []string
		first, last       time.Time
		lapSeconds, lapsM float64
		laps              int
		lat, lon          float64
		hasPoint          bool
		prevLat, prevLon  float64
		hasPrev           bool
		trackM            float64
		pointTime         time.Time
		seenRoot          bool
	)
	endPoint := func() {
		if !pointTime.IsZero() {
			if first.IsZero() {
				first = pointTime
			}
			last = pointTime
		}
		s.Samples++
		if hasPoint {
			s.HasGPS = true
			if hasPrev {
				trackM += haversine(prevLat, prevLon, lat, lon)
			}
			prevLat, prevLon, hasPrev = lat, lon, true
		}
		hasPoint, pointTime = false, time.Time{}
	}

	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errNoActivity
		}
		switch t := token.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if !seenRoot {
				if name != "gpx" && name != "trainingcenterdatabase" {
					return nil, errNoActivity
				}
				seenRoot = true
			}
			stack = append(stack, name)
			switch name {
			case "trkpt", "trackpoint":
				hasPoint, pointTime = false, time.Time{}
				if name == "trkpt" {
					lat, hasPoint = attrFloat(t, "lat")
					var ok bool
					lon, ok = attrFloat(t, "lon")
					hasPoint = hasPoint && ok
				}
			case "trkseg":
				hasPrev = false
			case "activity":
				for _, a := range t.Attr {
					if strings.EqualFold(a.Name.Local, "Sport") && s.Sport == "" {
						s.Sport = strings.ToLower(a.Value)
					}
				}
			case "lap":
				laps++
				for _, a := range t.Attr {
					if strings.EqualFold(a.Name.Local, "StartTime") {
						if at, err := time.Parse(time.RFC3339, a.Value); err == nil {
							s.startAt(at)
						}
					}
				}
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			if name == "trkpt" || name == "trackpoint" {
				endPoint()
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) == 0 {
				continue
			}
			text := strings.TrimSpace(string(t))
			if text == "" {
				continue
			}
			parent := ""
			if len(stack) > 1 {
				parent = stack[len(stack)-2]
			}
			switch stack[len(stack)-1] {
			case "time":
				if parent == "trkpt" || parent == "trackpoint" {
					if at, err := time.Parse(time.RFC3339, text); err == nil {
						pointTime = at
					}
				}
			case "type":
				if parent == "trk" && s.Sport == "" {
					s.Sport = strings.ToLower(text)
				}
			case "hr":
				hr.add(atoi(text))
			case "value":
				if parent == "heartratebpm" && inside(stack, "trackpoint") {
					hr.add(atoi(text))
				}
			case "latitudedegrees":
				lat, hasPoint = parseFloat(text)
			case "longitudedegrees":
				var ok bool
				lon, ok = parseFloat(text)
				hasPoint = hasPoint && ok
			case "totaltimeseconds":
				if parent == "lap" {
					if v, ok := parseFloat(text); ok {
						lapSeconds += v
					}
				}
			case "distancemeters":
				if parent == "lap" {
					if v, ok := parseFloat(text); ok {
						lapsM += v
					}
				}
			}
		}
	}
	if !seenRoot || (s.Samples == 0 && laps == 0) {
		return nil, errNoActivity
	}

	s.startAt(first)
	if !first.IsZero() && last.After(first) {
		s.ElapsedSeconds = ptr(last.Sub(first).Seconds())
	}
	if laps > 0 {
		s.TimerSeconds = ptr(lapSeconds)
		s.DistanceMeters = ptr(lapsM)
	} else if s.HasGPS {
		s.DistanceMeters = ptr(math.Round(trackM*100) / 100)
	}
	hr.fill(s)
	return s, nil
}

func inside(stack []string, name string) bool {
	for _, n := range stack {
		if n == name {
			return true
		}
	}
	return false
}

func attrFloat(t xml.StartElement, name string) (float64, bool) {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return parseFloat(a.Value)
		}
	}
	return 0, false
}

func parseFloat(text string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func atoi(text string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(text))
	return v
}

// haversine is the distance in metres between two points on the Earth.
func haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const earth = 6371008.8
	rad := math.Pi / 180
	dLat, dLon := (lat2-lat1)*rad, (lon2-lon1)*rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earth * math.Asin(math.Sqrt(a))
}

func ptr[T any](v T) *T { return &v }

func deref[T any](v *T) T {
	var zero T
	if v == nil {
		return zero
	}
	return *v
}
