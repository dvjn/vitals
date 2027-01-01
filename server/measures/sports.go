package measures

import "strings"

// SportGroup groups the sports sources name by the colour they're drawn in:
// run, walk, ride or other.
func SportGroup(sport string) string {
	switch SportName(sport) {
	case "run":
		return "run"
	case "walk", "hike":
		return "walk"
	case "ride":
		return "ride"
	}
	return "other"
}

// SportName is one name for a sport, for the names sources use: "run" for
// "RUNNING", "Outdoor Run" and "running_treadmill", and otherwise the
// source's own in lower case with spaces.
func SportName(sport string) string {
	s := strings.Join(strings.Fields(strings.NewReplacer("_", " ", ".", " ").Replace(strings.ToLower(sport))), " ")
	words := " " + s
	switch {
	case s == "":
		return "other"
	case strings.Contains(words, " run"), s == "treadmill":
		return "run"
	case strings.Contains(words, " walk"):
		return "walk"
	case strings.Contains(words, " hik"):
		return "hike"
	case strings.Contains(s, "cycl"), strings.Contains(words, " bik"), strings.Contains(words, " rid"):
		return "ride"
	}
	return s
}
