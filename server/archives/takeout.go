package archives

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"app/actions"
)

// readTakeout stores what it can read of a Google Takeout of Google Fit and
// Google Health, each record with every field as the file holds it:
//
//   - Fit/All Data: each data point, as "fit.<data type>" without the
//     "com.google." prefix (fit.heart_rate.bpm), keyed by its data source,
//     origin, start and end, and holding its file's data source.
//   - Fit/All Sessions: each session, as "fit.session", keyed by its start,
//     end, activity and app.
//   - Fit/Daily activity metrics: each day's totals, as
//     "fit.daily_activity_metrics" keyed by date, and each interval of a day's
//     file, as "fit.activity_metrics" keyed by its date and start.
//   - Fit/Activities, and any FIT, GPX or TCX file: each original activity
//     file, as "activity_file" (see sink.activityFile).
//   - Google Health: each row of a CSV and each element of a JSON array, as
//     "health.<name>": the file's name in snake case without its date
//     (health.heart_rate, health.user_sleep_stages), or for device events
//     "health.device_events.<name>". Rows with IDs of their own are keyed by
//     them (takeoutIDs); others by their time fields and data source.
//
// Files of settings, app state, surveys, commerce, notifications and social
// connections, and the READMEs, are skipped and counted, as is anything else
// that isn't CSV, JSON or an activity file. Other layouts, such as the legacy
// Fitbit export, are read the general way: a record per CSV row or JSON
// element, of a kind named after the file's path.
//
// A record keyed by fields gets "#2", "#3" when a later row of its kind has the
// same fields but different content; a row identical to one already read is
// a repeat and stored once.
func readTakeout(ctx context.Context, entries []entry, s *sink) error {
	t := &takeout{s: s}
	for _, entry := range entries {
		if entry.Dir {
			continue
		}
		if err := s.stopped(); err != nil {
			return err
		}
		if err := t.read(ctx, entry); errors.Is(err, errUnreadable) {
			s.skip()
		} else if err != nil {
			return err
		}
	}
	return nil
}

// errUnreadable marks an entry that isn't what its name says; it's skipped.
var errUnreadable = errors.New("unreadable entry")

// takeoutSkipped are the folders and files of a Takeout that hold no health
// data: settings, app and device state, surveys, commerce, notifications and
// social connections.
var takeoutSkipped = []*regexp.Regexp{
	regexp.MustCompile(`^google health/(commerce|email notifications settings|surveys|social)_googledata/`),
	regexp.MustCompile(`^google health/health fitness data_googledata/(` +
		`userappsettingdata|userlegacysettingdata|heartratenotificationsprofile|userdevicelanguage|` +
		`mobileappversion|deviceappinstallations|devicefirmwareapps|userpremiumsubscriptions|` +
		`labssurveyanswerrecords|useractivityrecognitionprocessingstate|calibrationstatusforreadinessandload` +
		`)[^/]*\.csv$`),
}

// takeoutIDs are the columns that identify a row, by kind, for files whose
// rows carry IDs of their own.
var takeoutIDs = map[string][]string{
	"health.app_content_history":            {"id"},
	"health.coaching_context_history":       {"coaching_context_id"},
	"health.device_registrations":           {"registration_id"},
	"health.device_trackers":                {"device_id"},
	"health.paired_devices":                 {"device_id"},
	"health.takeout_irn_afib_alert_windows": {"device_id", "start_time"},
	"health.user_activity_probabilities":    {"activity_probabilities_start", "activity_probabilities_end"},
	"health.user_conversations":             {"conversation_id", "message_id"},
	"health.user_exercises":                 {"exercise_id"},
	"health.user_profile":                   {"fitbit_id"},
	"health.user_sensor_compression_token":  {"token_start", "token_end", "version"},
	"health.user_sleep_scores":              {"sleep_id", "sleep_score_id"},
	"health.user_sleep_stages":              {"sleep_id", "sleep_stage_id"},
	"health.user_sleeps":                    {"sleep_id"},
}

var (
	datedName = regexp.MustCompile(`[-_ ]?\d{4}-\d{2}(-\d{2})?([-_ ]+\d{4}-\d{2}(-\d{2})?)?$`)
	dayFile   = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\.csv$`)
	// keyField names the fields that place a row: its times, and what wrote
	// it or which setting it is. Times of a row's creation or last change
	// aren't among them, so a changed row is a new revision of the same record.
	keyField     = regexp.MustCompile(`(?i)time|date|start|end|^data[ _]source$|^setting_name$|^preference_name$`)
	changedField = regexp.MustCompile(`(?i)creat|updat|modif|callback|csl`)
)

// kindLimit is the length of the raw store's kind column.
const kindLimit = 64

type takeout struct {
	s *sink
	// kind and seen track the kind being read and the keys its records
	// have had, for numbering; they reset when the kind changes, since a
	// kind's files sit together in an archive.
	kind string
	seen map[[16]byte]*keyUse
}

type keyUse struct {
	contents [][16]byte
}

func (t *takeout) read(ctx context.Context, e entry) error {
	rel := strings.ToLower(e.Name)
	rel = strings.TrimPrefix(rel, "takeout/")
	base := path.Base(rel)
	switch {
	case strings.HasSuffix(rel, ".txt") || skipped(rel):
		return errUnreadable
	case activityFormat(rel) != "":
		_, err := t.s.activityFile(ctx, e)
		if errors.Is(err, errUnreadable) {
			return nil
		}
		return err
	case strings.HasPrefix(rel, "fit/all data/") && strings.HasSuffix(rel, ".json"):
		return t.fitDataPoints(ctx, e)
	case strings.HasPrefix(rel, "fit/all sessions/") && strings.HasSuffix(rel, ".json"):
		return t.fitSession(ctx, e)
	case strings.HasPrefix(rel, "fit/daily activity metrics/") && strings.HasSuffix(rel, ".csv"):
		if day := dayFile.FindStringSubmatch(base); day != nil {
			return t.fitIntervals(ctx, e, day[1])
		}
		return t.rows(ctx, e, "fit.daily_activity_metrics")
	case strings.HasPrefix(rel, "google health/device events_googledata/") && strings.HasSuffix(rel, ".json"):
		return t.json(ctx, e, "health.device_events."+snake(stem(path.Base(e.Name))))
	case strings.HasPrefix(rel, "google health/") && strings.HasSuffix(rel, ".csv"):
		return t.rows(ctx, e, "health."+snake(stem(path.Base(e.Name))))
	case strings.HasSuffix(rel, ".csv"):
		return t.rows(ctx, e, pathKind(e.Name))
	case strings.HasSuffix(rel, ".json"):
		return t.json(ctx, e, pathKind(e.Name))
	default:
		return errUnreadable
	}
}

func skipped(rel string) bool {
	for _, pattern := range takeoutSkipped {
		if pattern.MatchString(rel) {
			return true
		}
	}
	return false
}

// stem is a file's name without its extension or a date at its end, so a
// metric's monthly files share one kind.
func stem(name string) string {
	name = strings.TrimSuffix(name, path.Ext(name))
	if trimmed := datedName.ReplaceAllString(name, ""); trimmed != "" {
		name = trimmed
	}
	return name
}

// snake is a name in lower snake case: "UserSleepStages" and "Heart Rate"
// become "user_sleep_stages" and "heart_rate".
func snake(name string) string {
	var out strings.Builder
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case unicode.IsUpper(r):
			if i > 0 && (unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]) && unicode.IsUpper(runes[i-1]))) {
				out.WriteByte('_')
			}
			out.WriteRune(unicode.ToLower(r))
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			out.WriteRune(r)
		default:
			if out.Len() > 0 && !strings.HasSuffix(out.String(), "_") {
				out.WriteByte('_')
			}
		}
	}
	return limitKind(strings.Trim(out.String(), "_"))
}

// pathKind names a file of an unknown layout after its path in the archive,
// lowercased, without the Takeout folder, its extension or a date in its
// name.
func pathKind(name string) string {
	name = strings.TrimSuffix(strings.ToLower(name), ".gz")
	name = strings.TrimPrefix(name, "takeout/")
	dir, base := path.Split(name)
	return limitKind(strings.ReplaceAll(dir+stem(base), " ", "_"))
}

func limitKind(kind string) string {
	for len(kind) > kindLimit {
		_, rest, found := strings.Cut(kind, "/")
		if !found {
			return kind[len(kind)-kindLimit:]
		}
		kind = rest
	}
	return kind
}

// fitDataPoints reads a Fit "All Data" file, an object of its "Data Source"
// and its "Data Points", streaming the points.
func (t *takeout) fitDataPoints(ctx context.Context, e entry) error {
	contents, err := e.Open()
	if err != nil {
		return err
	}
	defer contents.Close()
	decoder := json.NewDecoder(bufio.NewReader(contents))
	decoder.UseNumber()
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return errUnreadable
	}

	var source string
	var early []json.RawMessage
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return errUnreadable
		}
		switch token {
		case "Data Source":
			if err := decoder.Decode(&source); err != nil {
				return errUnreadable
			}
			for _, point := range early {
				if err := t.fitDataPoint(ctx, source, point); err != nil {
					return err
				}
			}
			early = nil
		case "Data Points":
			if token, err := decoder.Token(); err != nil || token != json.Delim('[') {
				return errUnreadable
			}
			for decoder.More() {
				var point json.RawMessage
				if err := decoder.Decode(&point); err != nil {
					return errUnreadable
				}
				if source == "" {
					early = append(early, point)
					continue
				}
				if err := t.fitDataPoint(ctx, source, point); err != nil {
					return err
				}
			}
			if _, err := decoder.Token(); err != nil {
				return errUnreadable
			}
		default:
			var skip json.RawMessage
			if err := decoder.Decode(&skip); err != nil {
				return errUnreadable
			}
		}
	}
	for _, point := range early {
		if err := t.fitDataPoint(ctx, source, point); err != nil {
			return err
		}
	}
	return nil
}

func (t *takeout) fitDataPoint(ctx context.Context, source string, raw json.RawMessage) error {
	var point map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&point); err != nil || point == nil {
		t.s.skip()
		return nil
	}
	dataType := scalar(point["dataTypeName"])
	if dataType == "" {
		t.s.skip()
		return nil
	}
	point["dataSource"] = source
	payload, err := json.Marshal(point)
	if err != nil {
		return err
	}
	start := scalar(point["startTimeNanos"])
	input := actions.RawInput{
		Kind:       limitKind("fit." + strings.TrimPrefix(dataType, "com.google.")),
		ExternalID: hashID(source, scalar(point["originDataSourceId"]), start, scalar(point["endTimeNanos"])),
		RecordedAt: nanos(start),
		Payload:    payload,
	}
	return t.s.add(ctx, input)
}

// fitSession reads a Fit "All Sessions" file, one session.
func (t *takeout) fitSession(ctx context.Context, e entry) error {
	whole, err := readJSONFile(e)
	if err != nil {
		return err
	}
	var session map[string]any
	decoder := json.NewDecoder(bytes.NewReader(whole))
	decoder.UseNumber()
	if decoder.Decode(&session) != nil || session == nil {
		return errUnreadable
	}
	app, _ := session["application"].(map[string]any)
	start := scalar(session["startTime"])
	return t.s.add(ctx, actions.RawInput{
		Kind:       "fit.session",
		ExternalID: hashID(start, scalar(session["endTime"]), scalar(session["fitnessActivity"]), scalar(app["packageName"])),
		RecordedAt: parseTime(start),
		Payload:    whole,
	})
}

// fitIntervals reads a day's file of Fit activity metrics, whose rows give
// only the time of day; the date comes from the file's name.
func (t *takeout) fitIntervals(ctx context.Context, e entry, day string) error {
	return t.eachRow(e, func(names []string, row map[string]any) error {
		start := scalar(row["Start time"])
		payload, err := json.Marshal(row)
		if err != nil {
			return err
		}
		return t.s.add(ctx, actions.RawInput{
			Kind:       "fit.activity_metrics",
			ExternalID: day + "T" + start,
			RecordedAt: parseTime(day + "T" + start),
			Payload:    payload,
		})
	})
}

// rows reads a CSV file, a record per row.
func (t *takeout) rows(ctx context.Context, e entry, kind string) error {
	return t.eachRow(e, func(names []string, row map[string]any) error {
		payload, err := json.Marshal(row)
		if err != nil {
			return err
		}
		return t.add(ctx, kind, payload, names, row)
	})
}

func (t *takeout) eachRow(e entry, each func(names []string, row map[string]any) error) error {
	contents, err := e.Open()
	if err != nil {
		return err
	}
	defer contents.Close()
	rows := csv.NewReader(bufio.NewReaderSize(contents, 1<<20))
	rows.FieldsPerRecord = -1
	rows.LazyQuotes = true
	rows.ReuseRecord = true
	header, err := rows.Read()
	if err != nil {
		return errUnreadable
	}
	names := columnNames(header)
	for {
		values, err := rows.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if !badRow(err) {
			return err
		}
		if err != nil {
			t.s.skip()
			continue
		}
		row := make(map[string]any, len(names))
		for i, name := range names {
			if i < len(values) {
				row[name] = values[i]
			}
		}
		if err := each(names, row); err != nil {
			return err
		}
	}
}

// badRow says whether a row's error is of the row alone, or nil, so the rows
// after it can still be read.
func badRow(err error) bool {
	_, bad := errors.AsType[*csv.ParseError](err)
	return bad || err == nil
}

// jsonLimit is the most of a JSON file read whole, when it isn't an array.
const jsonLimit = 64 << 20

func readJSONFile(e entry) ([]byte, error) {
	contents, err := e.Open()
	if err != nil {
		return nil, err
	}
	defer contents.Close()
	whole, err := io.ReadAll(io.LimitReader(contents, jsonLimit+1))
	if err != nil {
		return nil, err
	}
	whole = bytes.TrimPrefix(whole, []byte("\xef\xbb\xbf"))
	if len(whole) > jsonLimit || !json.Valid(whole) {
		return nil, errUnreadable
	}
	return whole, nil
}

// json reads a JSON file: each element of an array, or the file's one value.
func (t *takeout) json(ctx context.Context, e entry, kind string) error {
	contents, err := e.Open()
	if err != nil {
		return err
	}
	defer contents.Close()
	buffered := bufio.NewReader(contents)
	first, err := firstByte(buffered)
	if err != nil {
		return errUnreadable
	}

	if first != '[' {
		whole, err := io.ReadAll(io.LimitReader(buffered, jsonLimit+1))
		if err != nil || len(whole) > jsonLimit || !json.Valid(whole) {
			return errUnreadable
		}
		return t.addJSON(ctx, kind, whole)
	}

	elements := json.NewDecoder(buffered)
	elements.UseNumber()
	if _, err := elements.Token(); err != nil {
		return errUnreadable
	}
	for elements.More() {
		var element json.RawMessage
		if err := elements.Decode(&element); err != nil {
			return errUnreadable
		}
		if err := t.addJSON(ctx, kind, element); err != nil {
			return err
		}
	}
	return nil
}

func firstByte(r *bufio.Reader) (byte, error) {
	for {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		if b == 0xEF { // a byte order mark
			if _, err := r.Discard(2); err != nil {
				return 0, err
			}
			continue
		}
		if !strings.ContainsRune(" \t\r\n", rune(b)) {
			return b, r.UnreadByte()
		}
	}
}

func (t *takeout) addJSON(ctx context.Context, kind string, element json.RawMessage) error {
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(element))
	decoder.UseNumber()
	if decoder.Decode(&object) != nil || object == nil {
		return t.add(ctx, kind, element, nil, nil)
	}
	names := make([]string, 0, len(object))
	for name := range object {
		names = append(names, name)
	}
	sort.Strings(names)
	return t.add(ctx, kind, element, names, object)
}

// add stores a record of the kind, keyed by the kind's ID columns, or by its
// fields that place it (see keyField), or else by its whole content. A
// record whose key and content repeat one already read is stored once.
func (t *takeout) add(ctx context.Context, kind string, payload json.RawMessage, names []string, fields map[string]any) error {
	var key strings.Builder
	key.WriteString(kind)
	input := actions.RawInput{Kind: kind, Payload: payload}

	columns := takeoutIDs[kind]
	if columns == nil {
		for _, name := range names {
			if keyField.MatchString(name) && !changedField.MatchString(name) {
				columns = append(columns, name)
			}
		}
	}
	for _, name := range columns {
		key.WriteString("\x00" + name + "=" + scalar(fields[name]))
	}
	if len(columns) == 0 {
		key.WriteString("\x00")
		key.Write(payload)
	}
	input.RecordedAt = recordedAt(names, fields)

	id, repeat := t.next(kind, key.String(), payload)
	if repeat {
		t.s.repeat()
		return nil
	}
	input.ExternalID = id
	return t.s.add(ctx, input)
}

// next is the ID of a record with the key and content, numbered when an
// earlier record of the kind had the key but other content; repeat is true
// when one had both.
func (t *takeout) next(kind, key string, content []byte) (id string, repeat bool) {
	if kind != t.kind {
		t.kind, t.seen = kind, map[[16]byte]*keyUse{}
	}
	sum := sha256.Sum256([]byte(key))
	var short [16]byte
	copy(short[:], sum[:])
	id = hex.EncodeToString(sum[:20])

	contentSum := sha256.Sum256(content)
	var c [16]byte
	copy(c[:], contentSum[:])

	use := t.seen[short]
	if use == nil {
		t.seen[short] = &keyUse{contents: [][16]byte{c}}
		return id, false
	}
	for _, seen := range use.contents {
		if seen == c {
			return "", true
		}
	}
	use.contents = append(use.contents, c)
	return id + "#" + strconv.Itoa(len(use.contents)), false
}

// recordedAt is when a record happened: its first readable start, then
// timestamp, date or time, then end field.
func recordedAt(names []string, fields map[string]any) *time.Time {
	for _, want := range []string{"start", "timestamp", "date", "time", "end"} {
		for _, name := range names {
			lower := strings.ToLower(name)
			if !strings.Contains(lower, want) || changedField.MatchString(name) {
				continue
			}
			if at := parseTime(scalar(fields[name])); at != nil {
				return at
			}
		}
	}
	return nil
}

func scalar(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case nil:
		return ""
	default:
		encoded, _ := json.Marshal(v)
		return string(encoded)
	}
}

// hashID is an ID made of the parts, which may be long.
func hashID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:20])
}

// nanos reads nanoseconds since the Unix epoch.
func nanos(text string) *time.Time {
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n <= 0 {
		return nil
	}
	at := time.Unix(0, n).UTC()
	return &at
}
