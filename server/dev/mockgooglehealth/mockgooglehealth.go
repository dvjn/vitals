// Package mockgooglehealth is a development-only stand-in for Google's
// OAuth endpoints and the Google Health API (v4 and v4beta), built from their documented
// requests and responses, serving synthetic data. Anyone who can reach it is
// approved at once.
package mockgooglehealth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
}

// Server holds the stand-in's tokens and data points. Its fields are for
// tests to arrange and inspect; lock Mu around them while it serves.
type Server struct {
	Config Config

	Mu sync.Mutex
	// Linked is whether the account is linked to Google Health; without it
	// the API answers ACCOUNT_NOT_LINKED.
	Linked bool
	// Enabled is whether the client's project has the API enabled; without
	// it the API answers SERVICE_DISABLED.
	Enabled bool
	// Refuse answers a data type's requests with a status, by its name.
	Refuse map[string]int
	// Points holds each data type's points, by the data type's name.
	Points map[string][]map[string]any
	// EveryDaysZones answers heart rate zones for every day asked for, as the
	// API does, instead of those in Points.
	EveryDaysZones bool
	// PageCap is the most points the API puts in a page, whatever pageSize
	// asks for, though its token goes on past all that pageSize covers, so
	// the points between are lost to whoever follows it.
	PageCap int
	// AccessLifetime is how long an access token holds.
	AccessLifetime time.Duration
	// Throttle answers this many next API requests 429.
	Throttle int
	// Before, when set, is called with each API request's path, once counted.
	Before func(path string)
	// Requests counts the API's requests, by path.
	Requests map[string]int
	// Revoked holds the tokens revoked.
	Revoked []string
	// Now is the stand-in's clock.
	Now func() time.Time

	codes   map[string]code
	access  map[string]accessToken
	refresh map[string]bool
}

type code struct {
	challenge, redirectURI, scope string
}

type accessToken struct {
	refresh string
	expires time.Time
}

const HealthUserID = "1234567890"

func New(cfg Config) *Server {
	return &Server{
		Config: cfg, Linked: true, Enabled: true, EveryDaysZones: true, PageCap: 5000, Refuse: map[string]int{}, Points: map[string][]map[string]any{},
		AccessLifetime: time.Hour, Requests: map[string]int{}, Now: time.Now,
		codes: map[string]code{}, access: map[string]accessToken{}, refresh: map[string]bool{},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /o/oauth2/v2/auth", s.authorize)
	mux.HandleFunc("POST /token", s.token)
	mux.HandleFunc("POST /revoke", s.revoke)
	mux.HandleFunc("GET /v4/users/me/identity", s.identity)
	mux.HandleFunc("GET /v4/users/me/dataTypes/{dataType}/dataPoints", s.list)
	mux.HandleFunc("GET /v4beta/users/me/dataTypes/{dataType}/dataPoints", s.list)
	return mux
}

// authorize approves at once, sending the code and state back.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch {
	case q.Get("client_id") != s.Config.ClientID:
		http.Error(w, "invalid_client", http.StatusBadRequest)
		return
	case q.Get("redirect_uri") != s.Config.RedirectURI:
		http.Error(w, "redirect_uri_mismatch", http.StatusBadRequest)
		return
	case q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "":
		http.Error(w, "invalid_request", http.StatusBadRequest)
		return
	}
	s.Mu.Lock()
	c := rand.Text()
	s.codes[c] = code{challenge: q.Get("code_challenge"), redirectURI: q.Get("redirect_uri"), scope: q.Get("scope")}
	s.Mu.Unlock()

	back, _ := url.Parse(q.Get("redirect_uri"))
	params := back.Query()
	params.Set("code", c)
	params.Set("state", q.Get("state"))
	params.Set("scope", q.Get("scope"))
	back.RawQuery = params.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || r.PostForm.Get("client_id") != s.Config.ClientID ||
		subtle.ConstantTimeCompare([]byte(r.PostForm.Get("client_secret")), []byte(s.Config.ClientSecret)) != 1 {
		oauthError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		c, ok := s.codes[r.PostForm.Get("code")]
		delete(s.codes, r.PostForm.Get("code"))
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || c.redirectURI != r.PostForm.Get("redirect_uri") || base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge {
			oauthError(w, http.StatusBadRequest, "invalid_grant")
			return
		}
		refresh := "1//mock-refresh-" + rand.Text()
		s.refresh[refresh] = true
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token": s.issue(refresh), "expires_in": int(s.AccessLifetime.Seconds()),
			"refresh_token": refresh, "scope": c.scope, "token_type": "Bearer",
		})
	case "refresh_token":
		refresh := r.PostForm.Get("refresh_token")
		if !s.refresh[refresh] {
			oauthError(w, http.StatusBadRequest, "invalid_grant")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token": s.issue(refresh), "expires_in": int(s.AccessLifetime.Seconds()), "token_type": "Bearer",
		})
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type")
	}
}

func (s *Server) issue(refresh string) string {
	token := "ya29.mock-" + rand.Text()
	s.access[token] = accessToken{refresh: refresh, expires: s.Now().Add(s.AccessLifetime)}
	return token
}

// revoke revokes a refresh token with the access tokens issued from it, or
// an access token.
func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	token := r.FormValue("token")
	s.Mu.Lock()
	defer s.Mu.Unlock()
	_, isAccess := s.access[token]
	if !s.refresh[token] && !isAccess {
		oauthError(w, http.StatusBadRequest, "invalid_token")
		return
	}
	s.Revoked = append(s.Revoked, token)
	delete(s.refresh, token)
	delete(s.access, token)
	for t, a := range s.access {
		if a.refresh == token {
			delete(s.access, t)
		}
	}
	w.WriteHeader(http.StatusOK)
}

// RevokeAll forgets every token, as when the person removes the app's
// access in their Google account.
func (s *Server) RevokeAll() {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.access, s.refresh = map[string]accessToken{}, map[string]bool{}
}

// authorized checks the request's bearer token and the account's link,
// counts the request, and answers when it can't go on.
func (s *Server) authorized(w http.ResponseWriter, r *http.Request) bool {
	s.Requests[r.URL.Path]++
	if s.Before != nil {
		s.Before(r.URL.Path)
	}
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if a, ok := s.access[token]; !ok || !s.Now().Before(a.expires) {
		apiError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Request had invalid authentication credentials.", "")
		return false
	}
	if s.Throttle > 0 {
		s.Throttle--
		w.Header().Set("Retry-After", "0")
		apiError(w, http.StatusTooManyRequests, "RESOURCE_EXHAUSTED", "Quota exceeded.", "")
		return false
	}
	if !s.Enabled {
		apiError(w, http.StatusForbidden, "PERMISSION_DENIED", "Google Health API has not been used in project 1 before or it is disabled.", "SERVICE_DISABLED")
		return false
	}
	if !s.Linked {
		apiError(w, http.StatusBadRequest, "FAILED_PRECONDITION", "The account is not linked to Google Health.", "ACCOUNT_NOT_LINKED")
		return false
	}
	return true
}

func (s *Server) identity(w http.ResponseWriter, r *http.Request) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if !s.authorized(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": "users/me/identity", "healthUserId": HealthUserID, "legacyUserId": "ABC123",
	})
}

// Record is how a data type's points are placed in time.
type Record int

const (
	Interval Record = iota
	Sample
	Daily
	Exercise
	SleepSession
)

// DataTypes is the documented record type of each data type it lists
// (developers.google.com/health/data-types).
var DataTypes = map[string]Record{
	"active-energy-burned":                Interval,
	"active-minutes":                      Interval,
	"active-zone-minutes":                 Interval,
	"activity-level":                      Interval,
	"altitude":                            Interval,
	"distance":                            Interval,
	"heart-rate-notification":             Interval,
	"sedentary-period":                    Interval,
	"steps":                               Interval,
	"swim-lengths-data":                   Interval,
	"time-in-heart-rate-zone":             Interval,
	"blood-glucose":                       Sample,
	"body-fat":                            Sample,
	"core-body-temperature":               Sample,
	"heart-rate":                          Sample,
	"heart-rate-variability":              Sample,
	"height":                              Sample,
	"oxygen-saturation":                   Sample,
	"respiratory-rate-sleep-summary":      Sample,
	"run-vo2-max":                         Sample,
	"running-vertical-oscillation":        Sample,
	"skin-temperature-sensors":            Sample,
	"speed":                               Sample,
	"step-cadence":                        Sample,
	"stride-length":                       Sample,
	"vo2-max":                             Sample,
	"weight":                              Sample,
	"daily-heart-rate-variability":        Daily,
	"daily-heart-rate-zones":              Daily,
	"daily-oxygen-saturation":             Daily,
	"daily-respiratory-rate":              Daily,
	"daily-resting-heart-rate":            Daily,
	"daily-sleep-temperature-derivations": Daily,
	"daily-vo2-max":                       Daily,
	"exercise":                            Exercise,
	"sleep":                               SleepSession,
}

// Beta is the data types that only v4beta serves.
var Beta = []string{
	"heart-rate-notification", "running-vertical-oscillation", "skin-temperature-sensors", "speed", "step-cadence", "stride-length",
}

// filterPaths is the fields a list filter may take, by record type, of
// those the stand-in compares (developers.google.com/health/filters).
var filterPaths = map[Record][]string{
	Interval:     {"interval.start_time", "interval.civil_start_time"},
	Sample:       {"sample_time.physical_time"},
	Daily:        {"date"},
	Exercise:     {"interval.civil_start_time"},
	SleepSession: {"interval.end_time"},
}

// A filter names its data type in snake case.
var term = regexp.MustCompile(`^\s*([a-z0-9_]+)\.([a-z_.]+)\s*(>=|<)\s*"([^"]+)"\s*$`)

// list serves a data type's points newest first, filtered and paged as
// users.dataTypes.dataPoints.list is.
func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if !s.authorized(w, r) {
		return
	}
	dataType := r.PathValue("dataType")
	record, ok := DataTypes[dataType]
	if !ok || slices.Contains(Beta, dataType) && !strings.HasPrefix(r.URL.Path, "/v4beta/") {
		apiError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid data type: "+dataType, "")
		return
	}
	if status := s.Refuse[dataType]; status != 0 {
		apiError(w, status, "REFUSED", "Refused "+strings.ReplaceAll(dataType, "-", "_")+".", "")
		return
	}
	field := camel(dataType)
	q := r.URL.Query()

	type bound struct {
		op    string
		value time.Time
	}
	var path string
	var bounds []bound
	if f := strings.TrimSpace(q.Get("filter")); f != "" {
		for t := range strings.SplitSeq(f, " AND ") {
			m := term.FindStringSubmatch(t)
			if m == nil || m[1] != strings.ReplaceAll(dataType, "-", "_") || !slices.Contains(filterPaths[record], m[2]) || (path != "" && path != m[2]) {
				apiError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid filter", "INVALID_DATA_POINT_FILTER")
				return
			}
			path = m[2]
			at, ok := filterValue(path, m[4])
			if !ok {
				apiError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "Invalid filter", "INVALID_DATA_POINT_FILTER")
				return
			}
			bounds = append(bounds, bound{m[3], at})
		}
	}

	var matched []map[string]any
	points := s.Points[dataType]
	if dataType == "daily-heart-rate-zones" && s.EveryDaysZones {
		first, last := time.Date(1778, 1, 1, 0, 0, 0, 0, time.UTC), s.Now().UTC()
		for _, b := range bounds {
			if b.op == ">=" && b.value.After(first) {
				first = b.value
			}
			if b.op == "<" && b.value.Before(last) {
				last = b.value
			}
		}
		points = nil
		for day := last.Truncate(24 * time.Hour); !day.Before(first); day = day.AddDate(0, 0, -1) {
			points = append(points, Point(dataType, day))
		}
	}
	for _, p := range points {
		at, ok := pointValue(p[field], path)
		if !ok {
			continue
		}
		in := true
		for _, b := range bounds {
			if (b.op == ">=" && at.Before(b.value)) || (b.op == "<" && !at.Before(b.value)) {
				in = false
			}
		}
		if in {
			matched = append(matched, p)
		}
	}
	slices.SortStableFunc(matched, func(a, b map[string]any) int {
		at, _ := pointValue(a[field], "start")
		bt, _ := pointValue(b[field], "start")
		return bt.Compare(at)
	})

	size, most := 1440, 10000
	if dataType == "sleep" || dataType == "exercise" {
		size, most = 25, 25
	}
	if n, err := strconv.Atoi(q.Get("pageSize")); err == nil && n > 0 {
		size = min(n, most)
	}
	offset, _ := strconv.Atoi(q.Get("pageToken"))
	end := min(offset+size, len(matched))
	page := matched[min(offset, end):end]
	if len(page) > s.PageCap {
		page = page[:s.PageCap]
	}
	body := map[string]any{"dataPoints": page}
	if end < len(matched) || min(offset, end)+len(page) < end {
		body["nextPageToken"] = strconv.Itoa(end)
	}
	writeJSON(w, http.StatusOK, body)
}

// filterValue reads a filter's value in the terms the field's path takes:
// an RFC 3339 time, a civil time or a date.
func filterValue(path, value string) (time.Time, bool) {
	var layout string
	switch path {
	case "interval.start_time", "sample_time.physical_time", "interval.end_time":
		layout = time.RFC3339
	case "interval.civil_start_time":
		layout = "2006-01-02T15:04:05"
		if len(value) == len(time.DateOnly) {
			layout = time.DateOnly
		}
	case "date":
		layout = time.DateOnly
	default:
		return time.Time{}, false
	}
	at, err := time.Parse(layout, value)
	return at, err == nil
}

// pointValue is the time of a point's body the filter path compares, or
// with "start" what the list sorts by.
func pointValue(body any, path string) (time.Time, bool) {
	m, _ := body.(map[string]any)
	interval, _ := m["interval"].(map[string]any)
	sample, _ := m["sampleTime"].(map[string]any)
	switch {
	case path == "date" || (path == "start" && m["date"] != nil):
		d, _ := m["date"].(map[string]any)
		year, _ := d["year"].(int)
		month, _ := d["month"].(int)
		day, _ := d["day"].(int)
		return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC), d != nil
	case path == "interval.civil_start_time":
		civil, _ := interval["civilStartTime"].(map[string]any)
		d, _ := civil["date"].(map[string]any)
		t, _ := civil["time"].(map[string]any)
		year, _ := d["year"].(int)
		month, _ := d["month"].(int)
		day, _ := d["day"].(int)
		hours, _ := t["hours"].(int)
		minutes, _ := t["minutes"].(int)
		return time.Date(year, time.Month(month), day, hours, minutes, 0, 0, time.UTC), d != nil
	case path == "interval.end_time":
		return parse(interval["endTime"])
	case interval != nil:
		return parse(interval["startTime"])
	case sample != nil:
		return parse(sample["physicalTime"])
	}
	return time.Time{}, false
}

func parse(v any) (time.Time, bool) {
	s, _ := v.(string)
	at, err := time.Parse(time.RFC3339Nano, s)
	return at, err == nil
}

// camel is a data type's field in a data point: heart-rate is heartRate.
func camel(dataType string) string {
	parts := strings.Split(dataType, "-")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

func oauthError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func apiError(w http.ResponseWriter, status int, code, message, reason string) {
	body := map[string]any{"code": status, "message": message, "status": code}
	if reason != "" {
		body["details"] = []map[string]any{{
			"@type":    "type.googleapis.com/google.rpc.ErrorInfo",
			"reason":   reason,
			"domain":   "health.googleapis.com",
			"metadata": map[string]string{"redirect_uri": "https://fitbit.google.com/auth/signup"},
		}}
	}
	writeJSON(w, status, map[string]any{"error": body})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

var device = map[string]any{
	"recordingMethod": "PASSIVELY_MEASURED",
	"device":          map[string]any{"manufacturer": "Google", "displayName": "Test band"},
	"platform":        "FITBIT",
}

func civil(at time.Time) map[string]any {
	return map[string]any{
		"date": map[string]any{"year": at.Year(), "month": int(at.Month()), "day": at.Day()},
		"time": map[string]any{"hours": at.Hour(), "minutes": at.Minute()},
	}
}

// Point is a data type's bare point: only when it was.
func Point(dataType string, at time.Time) map[string]any {
	at = at.UTC()
	body := map[string]any{}
	switch DataTypes[dataType] {
	case Sample:
		body["sampleTime"] = map[string]any{"physicalTime": at.Format(time.RFC3339), "utcOffset": "0s", "civilTime": civil(at)}
	case Daily:
		body["date"] = civil(at)["date"]
	default:
		end := at.Add(time.Minute)
		body["interval"] = map[string]any{
			"startTime": at.Format(time.RFC3339), "startUtcOffset": "0s",
			"endTime": end.Format(time.RFC3339), "endUtcOffset": "0s",
			"civilStartTime": civil(at), "civilEndTime": civil(end),
		}
	}
	point := map[string]any{"dataSource": device, camel(dataType): body}
	if dataType == "respiratory-rate-sleep-summary" {
		// The API names these points without their ids.
		point["name"] = fmt.Sprintf("users/%s/dataTypes/%s/dataPoints/", HealthUserID, dataType)
	}
	return point
}

// HeartRate is a heart-rate sample.
func HeartRate(at time.Time, bpm int) map[string]any {
	return map[string]any{"dataSource": device, "heartRate": map[string]any{
		"sampleTime":     map[string]any{"physicalTime": at.UTC().Format(time.RFC3339), "utcOffset": "0s", "civilTime": civil(at)},
		"beatsPerMinute": strconv.Itoa(bpm),
	}}
}

// Steps is a minute's step count.
func Steps(start time.Time, count int) map[string]any {
	end := start.Add(time.Minute)
	return map[string]any{"dataSource": device, "steps": map[string]any{
		"interval": map[string]any{
			"startTime": start.UTC().Format(time.RFC3339), "startUtcOffset": "0s",
			"endTime": end.UTC().Format(time.RFC3339), "endUtcOffset": "0s",
			"civilStartTime": civil(start), "civilEndTime": civil(end),
		},
		"count": strconv.Itoa(count),
	}}
}

// DailyRestingHeartRate is a day's resting heart rate.
func DailyRestingHeartRate(day time.Time, bpm int) map[string]any {
	return map[string]any{"dataSource": device, "dailyRestingHeartRate": map[string]any{
		"date":           map[string]any{"year": day.Year(), "month": int(day.Month()), "day": day.Day()},
		"beatsPerMinute": strconv.Itoa(bpm),
	}}
}

// Sleep is a night's sleep session, which the API names.
func Sleep(id string, start, end time.Time) map[string]any {
	return map[string]any{
		"name":       fmt.Sprintf("users/%s/dataTypes/sleep/dataPoints/%s", HealthUserID, id),
		"dataSource": device,
		"sleep": map[string]any{
			"interval": map[string]any{
				"startTime": start.UTC().Format(time.RFC3339), "startUtcOffset": "0s",
				"endTime": end.UTC().Format(time.RFC3339), "endUtcOffset": "0s",
				"civilStartTime": civil(start), "civilEndTime": civil(end),
			},
			"type": "STAGES",
			"stages": []map[string]any{
				{"type": "LIGHT", "startTime": start.UTC().Format(time.RFC3339), "endTime": end.UTC().Format(time.RFC3339)},
			},
			"summary": map[string]any{"minutesAsleep": strconv.Itoa(int(end.Sub(start).Minutes()))},
		},
	}
}

// Seed fills the stand-in with days of synthetic data ending at end: heart
// rate every five minutes, steps by the minute through the day, a resting
// heart rate a day and a night's sleep.
func (s *Server) Seed(end time.Time, days int) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	end = end.UTC().Truncate(time.Hour)
	for d := range days {
		day := end.Add(-time.Duration(d) * 24 * time.Hour).Truncate(24 * time.Hour)
		for m := 0; m < 24*60; m += 5 {
			at := day.Add(time.Duration(m) * time.Minute)
			if at.After(end) {
				break
			}
			s.Points["heart-rate"] = append(s.Points["heart-rate"], HeartRate(at, 55+(m/5+d)%40))
			if m >= 8*60 && m < 20*60 && m%15 == 0 {
				s.Points["steps"] = append(s.Points["steps"], Steps(at, 20+(m+d)%90))
			}
		}
		s.Points["daily-resting-heart-rate"] = append(s.Points["daily-resting-heart-rate"], DailyRestingHeartRate(day, 52+d%6))
		s.Points["sleep"] = append(s.Points["sleep"], Sleep(fmt.Sprintf("night-%d", d), day.Add(-2*time.Hour), day.Add(6*time.Hour)))
	}
}
