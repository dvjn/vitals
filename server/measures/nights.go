package measures

import "time"

// Asleep is the minutes a sleep's source says were slept, or how long it
// lasted when it says none.
func (s Session) Asleep() float64 {
	if s.AsleepMinutes != nil {
		return *s.AsleepMinutes
	}
	return s.End.Sub(s.Start).Minutes()
}

// Nights is each day's night: the sleep that ended on it in the timezone, by
// date, and of a day's several sleeps the one with stages, then the longest.
func Nights(sleeps []Occasion, loc *time.Location) map[string]Occasion {
	nights := map[string]Occasion{}
	for _, s := range sleeps {
		date := s.End.In(loc).Format(time.DateOnly)
		had, ok := nights[date]
		if ok && (had.Staged() && !s.Staged() || had.Staged() == s.Staged() && had.Asleep() >= s.Asleep()) {
			continue
		}
		nights[date] = s
	}
	return nights
}
