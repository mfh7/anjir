package config

import (
	"fmt"
	"strings"
	"time"
)

// Window is one weekly not_during window: the days it covers, a start and end
// time of day, and a fixed UTC offset. Start is inclusive, end exclusive.
type Window struct {
	days   []time.Weekday
	start  int // minutes after midnight
	end    int
	offset int // seconds east of UTC
	text   string
}

// parseWindow parses "<days> <HH:MM>-<HH:MM> <±HH:MM>"; a window never
// crosses midnight, so a second entry covers that.
func parseWindow(s string) (Window, error) {
	fields := strings.Fields(s)
	if len(fields) != 3 {
		return Window{}, fmt.Errorf("want <days> <HH:MM>-<HH:MM> <±HH:MM>, got %q", s)
	}
	days, err := parseDays(fields[0])
	if err != nil {
		return Window{}, err
	}
	start, end, err := parseSpan(fields[1])
	if err != nil {
		return Window{}, err
	}
	offset, err := parseOffset(fields[2])
	if err != nil {
		return Window{}, err
	}
	return Window{days: days, start: start, end: end, offset: offset, text: s}, nil
}

// parseDays parses a weekday, a range, or a comma list into the days it covers.
func parseDays(s string) ([]time.Weekday, error) {
	names := map[string]time.Weekday{
		"Sun": time.Sunday, "Mon": time.Monday, "Tue": time.Tuesday,
		"Wed": time.Wednesday, "Thu": time.Thursday, "Fri": time.Friday,
		"Sat": time.Saturday,
	}
	day := func(name string) (time.Weekday, error) {
		d, ok := names[name]
		if !ok {
			return 0, fmt.Errorf("unknown day %q", name)
		}
		return d, nil
	}
	if first, last, ok := strings.Cut(s, "-"); ok {
		a, err := day(first)
		if err != nil {
			return nil, err
		}
		b, err := day(last)
		if err != nil {
			return nil, err
		}
		var out []time.Weekday
		for d := a; ; d = (d + 1) % 7 {
			out = append(out, d)
			if d == b {
				break
			}
		}
		return out, nil
	}
	var out []time.Weekday
	for _, name := range strings.Split(s, ",") {
		d, err := day(name)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// parseSpan parses "HH:MM-HH:MM" into start and end minutes after midnight.
func parseSpan(s string) (int, int, error) {
	startText, endText, ok := strings.Cut(s, "-")
	if !ok {
		return 0, 0, fmt.Errorf("want HH:MM-HH:MM, got %q", s)
	}
	start, err := parseClock(startText)
	if err != nil {
		return 0, 0, err
	}
	end, err := parseClock(endText)
	if err != nil {
		return 0, 0, err
	}
	if start >= end {
		return 0, 0, fmt.Errorf("window %q does not start before it ends", s)
	}
	return start, end, nil
}

// parseClock parses "HH:MM" into minutes after midnight.
func parseClock(s string) (int, error) {
	hourText, minuteText, ok := strings.Cut(s, ":")
	if !ok {
		return 0, fmt.Errorf("want HH:MM, got %q", s)
	}
	hour, ok := twoDigits(hourText)
	if !ok || hour > 23 {
		return 0, fmt.Errorf("bad hour in %q", s)
	}
	minute, ok := twoDigits(minuteText)
	if !ok || minute > 59 {
		return 0, fmt.Errorf("bad minute in %q", s)
	}
	return hour*60 + minute, nil
}

// twoDigits parses exactly two decimal digits.
func twoDigits(s string) (int, bool) {
	if len(s) != 2 || s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
		return 0, false
	}
	return int(s[0]-'0')*10 + int(s[1]-'0'), true
}

// parseOffset parses "±HH:MM" into seconds east of UTC.
func parseOffset(s string) (int, error) {
	if len(s) != 6 || (s[0] != '+' && s[0] != '-') || s[3] != ':' {
		return 0, fmt.Errorf("want ±HH:MM, got %q", s)
	}
	hour, ok := twoDigits(s[1:3])
	if !ok || hour > 23 {
		return 0, fmt.Errorf("bad offset %q", s)
	}
	minute, ok := twoDigits(s[4:6])
	if !ok || minute > 59 {
		return 0, fmt.Errorf("bad offset %q", s)
	}
	seconds := hour*3600 + minute*60
	if s[0] == '-' {
		seconds = -seconds
	}
	return seconds, nil
}

// Contains reports whether t falls inside the window, in the window's fixed
// offset.
func (w Window) Contains(t time.Time) bool {
	local := t.In(time.FixedZone("", w.offset))
	for _, d := range w.days {
		if local.Weekday() != d {
			continue
		}
		minutes := local.Hour()*60 + local.Minute()
		return minutes >= w.start && minutes < w.end
	}
	return false
}

// ModelOff returns the not_during window of model that contains t, and
// whether one does.
func (p Project) ModelOff(model string, t time.Time) (string, bool) {
	for _, text := range p.Models[model].NotDuring {
		w, err := parseWindow(text)
		if err != nil {
			continue
		}
		if w.Contains(t) {
			return w.text, true
		}
	}
	return "", false
}
