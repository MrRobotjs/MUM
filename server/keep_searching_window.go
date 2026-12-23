package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Allowed Search Window: comma-separated HH:MM-HH:MM ranges of the MUM
// server's local time. The start is included and the end is not; a range
// whose end comes before its start runs over midnight. Blank means any time.

// clockRange is one range in minutes after midnight.
type clockRange struct{ start, end int }

const maxWindowRanges = 24

var clockRangePattern = regexp.MustCompile(`^(\d{2}):(\d{2})-(\d{2}):(\d{2})$`)

func parseAllowedWindow(spec string) ([]clockRange, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	pieces := strings.Split(spec, ",")
	if len(pieces) > maxWindowRanges {
		return nil, fmt.Errorf("Use at most %d time ranges.", maxWindowRanges)
	}
	ranges := make([]clockRange, 0, len(pieces))
	for _, piece := range pieces {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			return nil, errors.New("Empty time range in the search window.")
		}
		m := clockRangePattern.FindStringSubmatch(piece)
		if m == nil {
			return nil, fmt.Errorf("Invalid time range %q. Use HH:MM-HH:MM, for example 09:00-23:00.", piece)
		}
		// The pattern holds two digits in each part.
		sh, _ := strconv.Atoi(m[1])
		sm, _ := strconv.Atoi(m[2])
		eh, _ := strconv.Atoi(m[3])
		em, _ := strconv.Atoi(m[4])
		if sh > 23 || eh > 23 || sm > 59 || em > 59 {
			return nil, fmt.Errorf("Out-of-range time in %q. Hours 00-23, minutes 00-59.", piece)
		}
		r := clockRange{sh*60 + sm, eh*60 + em}
		if r.start == r.end {
			return nil, fmt.Errorf("Time range %q has no length (start equals end).", piece)
		}
		ranges = append(ranges, r)
	}
	return ranges, nil
}

// inAllowedWindow reports whether t, in the server's local time, falls in
// one of the ranges. No ranges means any time.
func inAllowedWindow(ranges []clockRange, t time.Time) bool {
	if len(ranges) == 0 {
		return true
	}
	local := t.In(time.Local)
	now := local.Hour()*60 + local.Minute()
	for _, r := range ranges {
		if r.start < r.end && now >= r.start && now < r.end || r.start > r.end && (now >= r.start || now < r.end) {
			return true
		}
	}
	return false
}

func validAllowedWindow(spec string) bool {
	_, err := parseAllowedWindow(spec)
	return err == nil
}
