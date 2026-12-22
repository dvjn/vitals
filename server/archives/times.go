package archives

import (
	"strings"
	"time"
)

// layouts are the ways archives write a moment, tried in order. One without
// a zone is read as UTC.
var layouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999 -0700",
	"2006-01-02 15:04:05.999999999 MST",
	"2006-01-02 15:04:05.999999999",
	"Jan 2, 2006, 3:04:05 PM",
	"Jan 2, 2006, 15:04:05",
	"2 Jan 2006, 15:04:05",
	"02.01.2006, 15:04:05",
	"01/02/06 15:04:05",
	"01/02/2006 15:04:05",
	"2006-01-02",
}

// parseTime reads a moment an archive wrote, or nil when it's in no layout
// known.
func parseTime(text string) *time.Time {
	text = strings.Join(strings.Fields(strings.NewReplacer("\u202f", " ", "\u00a0", " ").Replace(text)), " ")
	if text == "" {
		return nil
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, text); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}
