package archives

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strings"
	"time"

	"github.com/muktihari/fit/decoder"
	"github.com/muktihari/fit/profile/basetype"
	"github.com/muktihari/fit/profile/filedef"
)

// Track is the shape of an activity, small enough to draw: its route and,
// over its time, heart rate and speed. A part the file doesn't hold is left
// out.
type Track struct {
	// Route is the path, at most RoutePoints points, each [x, y] within a unit
	// box: north up, its longer side spanning 0 to 1, centred on the shorter.
	Route [][2]float64 `json:"route,omitempty"`
	// HeartRate and Speed (m/s) are averages over SeriesPoints equal slices of
	// the series' time; a slice without a sample takes its neighbour's.
	HeartRate []float64 `json:"heart_rate,omitempty"`
	Speed     []float64 `json:"speed,omitempty"`
}

const (
	RoutePoints  = 200
	SeriesPoints = 120
)

// point is one sample of an activity file. A value it lacks is NaN, or zero
// for the time.
type point struct {
	at                 time.Time
	lat, lon, hr, dist float64
}

func emptyPoint() point {
	nan := math.NaN()
	return point{lat: nan, lon: nan, hr: nan, dist: nan}
}

func (p point) hasPosition() bool { return !math.IsNaN(p.lat) && !math.IsNaN(p.lon) }

// ReadTrack draws the track of an activity file of the format. Its series are
// of the time from one moment to another, or of all its points' when those are
// zero.
func ReadTrack(format string, data []byte, from, to time.Time) (*Track, error) {
	var (
		points []point
		err    error
	)
	switch format {
	case "fit":
		points, err = fitPoints(data)
	case "gpx", "tcx":
		points, err = xmlPoints(data)
	default:
		err = errNoActivity
	}
	if err != nil {
		return nil, err
	}
	fillDistance(points)
	if from.IsZero() {
		from, to = timesOf(points)
	}
	of := timeSlices(points, from, to)
	return &Track{
		Route:     route(points),
		HeartRate: series(points, of, func(p point) float64 { return p.hr }),
		Speed:     speeds(points, of),
	}, nil
}

func fitPoints(data []byte) (points []point, err error) {
	defer func() {
		if recover() != nil {
			points, err = nil, errNoActivity
		}
	}()
	fit, err := decoder.New(bytes.NewReader(data)).Decode()
	if err != nil {
		return nil, errNoActivity
	}
	activity := filedef.NewActivity(fit.Messages...)
	for _, r := range activity.Records {
		p := emptyPoint()
		p.at = r.Timestamp
		if r.PositionLat != basetype.Sint32Invalid && r.PositionLong != basetype.Sint32Invalid {
			p.lat, p.lon = r.PositionLatDegrees(), r.PositionLongDegrees()
		}
		if r.HeartRate != basetype.Uint8Invalid && r.HeartRate > 0 {
			p.hr = float64(r.HeartRate)
		}
		p.dist = r.DistanceScaled()
		// A sample holding only its time, as some apps write between others,
		// says nothing.
		if !p.hasPosition() && math.IsNaN(p.hr) && math.IsNaN(p.dist) {
			continue
		}
		points = append(points, p)
	}
	if len(points) == 0 {
		return nil, errNoActivity
	}
	return points, nil
}

// xmlPoints reads the track points of a GPX file or the trackpoints of a TCX
// file.
func xmlPoints(data []byte) ([]point, error) {
	var (
		points  []point
		stack   []string
		current point
		inPoint bool
	)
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
			stack = append(stack, name)
			if name == "trkpt" || name == "trackpoint" {
				current, inPoint = emptyPoint(), true
				if lat, ok := attrFloat(t, "lat"); ok {
					if lon, ok := attrFloat(t, "lon"); ok {
						current.lat, current.lon = lat, lon
					}
				}
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			if inPoint && (name == "trkpt" || name == "trackpoint") {
				points = append(points, current)
				inPoint = false
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if !inPoint || len(stack) == 0 {
				continue
			}
			text := strings.TrimSpace(string(t))
			parent := ""
			if len(stack) > 1 {
				parent = stack[len(stack)-2]
			}
			switch stack[len(stack)-1] {
			case "time":
				if at, err := time.Parse(time.RFC3339, text); err == nil {
					current.at = at
				}
			case "hr":
				current.hr = positive(text)
			case "value":
				if parent == "heartratebpm" {
					current.hr = positive(text)
				}
			case "latitudedegrees":
				if v, ok := parseFloat(text); ok {
					current.lat = v
				}
			case "longitudedegrees":
				if v, ok := parseFloat(text); ok {
					current.lon = v
				}
			case "distancemeters":
				if v, ok := parseFloat(text); ok {
					current.dist = v
				}
			}
		}
	}
	if len(points) == 0 {
		return nil, errNoActivity
	}
	return points, nil
}

func positive(text string) float64 {
	if v, ok := parseFloat(text); ok && v > 0 {
		return v
	}
	return math.NaN()
}

// fillDistance gives every point a distance from the start: the file's own
// where it has one, else the distance along the route so far.
func fillDistance(points []point) {
	var along float64
	var prev *point
	for i := range points {
		p := &points[i]
		if p.hasPosition() {
			if prev != nil {
				along += haversine(prev.lat, prev.lon, p.lat, p.lon)
			}
			prev = p
		}
		if math.IsNaN(p.dist) && prev != nil {
			p.dist = along
		}
	}
}

// route projects the positions onto a plane, scaling longitude by the
// latitude so the shape stays true, and fits them into a unit box.
func route(points []point) [][2]float64 {
	var positions []point
	for _, p := range points {
		if p.hasPosition() {
			positions = append(positions, p)
		}
	}
	if len(positions) < 2 {
		return nil
	}

	var meanLat float64
	for _, p := range positions {
		meanLat += p.lat
	}
	scale := math.Cos(meanLat / float64(len(positions)) * math.Pi / 180)

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	xy := make([][2]float64, len(positions))
	for i, p := range positions {
		x, y := p.lon*scale, -p.lat
		xy[i] = [2]float64{x, y}
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}
	span := math.Max(maxX-minX, maxY-minY)
	if span == 0 {
		return nil
	}
	padX, padY := (span-(maxX-minX))/2, (span-(maxY-minY))/2

	n := min(len(xy), RoutePoints)
	out := make([][2]float64, n)
	for i := range n {
		p := xy[int(math.Round(float64(i)*float64(len(xy)-1)/float64(max(1, n-1))))]
		out[i] = [2]float64{round3((p[0] - minX + padX) / span), round3((p[1] - minY + padY) / span)}
	}
	return out
}

// timesOf is the times of the first and last points.
func timesOf(points []point) (first, last time.Time) {
	for _, p := range points {
		if p.at.IsZero() {
			continue
		}
		if first.IsZero() || p.at.Before(first) {
			first = p.at
		}
		if p.at.After(last) {
			last = p.at
		}
	}
	return first, last
}

// timeSlices splits a stretch of time into SeriesPoints equal slices and gives
// each point's slice, -1 for one outside it, or nil when it has no length.
func timeSlices(points []point, first, last time.Time) []int {
	span := last.Sub(first)
	if span <= 0 {
		return nil
	}
	of := make([]int, len(points))
	for i, p := range points {
		if p.at.IsZero() || p.at.Before(first) || p.at.After(last) {
			of[i] = -1
			continue
		}
		of[i] = min(SeriesPoints-1, int(float64(p.at.Sub(first))/float64(span)*SeriesPoints))
	}
	return of
}

// series averages a value over each slice of time.
func series(points []point, of []int, value func(point) float64) []float64 {
	if of == nil {
		return nil
	}
	sums, counts := make([]float64, SeriesPoints), make([]int, SeriesPoints)
	for i, p := range points {
		if v := value(p); of[i] >= 0 && !math.IsNaN(v) {
			sums[of[i]] += v
			counts[of[i]]++
		}
	}
	return filled(sums, counts)
}

// speeds is each slice's distance over its time, in m/s.
func speeds(points []point, of []int) []float64 {
	if of == nil {
		return nil
	}
	type edge struct {
		at   time.Time
		dist float64
	}
	firsts, lasts := make([]*edge, SeriesPoints), make([]*edge, SeriesPoints)
	var prev *edge
	for i, p := range points {
		if of[i] < 0 || math.IsNaN(p.dist) {
			continue
		}
		e := &edge{p.at, p.dist}
		s := of[i]
		if firsts[s] == nil {
			// A slice starts where the one before ended, so no distance falls
			// between slices.
			firsts[s] = e
			if prev != nil {
				firsts[s] = prev
			}
		}
		lasts[s] = e
		prev = e
	}

	sums, counts := make([]float64, SeriesPoints), make([]int, SeriesPoints)
	found := false
	for s := range SeriesPoints {
		if firsts[s] == nil || lasts[s] == nil {
			continue
		}
		seconds := lasts[s].at.Sub(firsts[s].at).Seconds()
		if seconds <= 0 {
			continue
		}
		sums[s] = math.Max(0, lasts[s].dist-firsts[s].dist) / seconds
		counts[s] = 1
		found = true
	}
	if !found {
		return nil
	}
	return filled(sums, counts)
}

// filled turns sums and counts into averages, a slice without samples taking
// its nearest earlier neighbour's, or its nearest later one's at the start.
// Without a sample at all it's nil.
func filled(sums []float64, counts []int) []float64 {
	out := make([]float64, len(sums))
	first := -1
	for i := range sums {
		if counts[i] > 0 {
			out[i] = math.Round(sums[i]/float64(counts[i])*100) / 100
			if first < 0 {
				first = i
			}
		} else if first >= 0 {
			out[i] = out[i-1]
		}
	}
	if first < 0 {
		return nil
	}
	for i := range first {
		out[i] = out[first]
	}
	return out
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
