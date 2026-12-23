package main

import (
	"strings"
	"testing"
	"time"
)

func TestAllowedSearchWindowParsing(t *testing.T) {
	at := func(clock string) time.Time {
		parsed, err := time.ParseInLocation("15:04", clock, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return time.Date(2026, 12, 22, parsed.Hour(), parsed.Minute(), 30, 0, time.Local)
	}
	for _, c := range []struct {
		spec string
		in   []string
		out  []string
	}{
		{"", []string{"00:00", "12:00", "23:59"}, nil},
		{"   ", []string{"03:00"}, nil},
		{"09:00-12:00", []string{"09:00", "11:59"}, []string{"08:59", "12:00", "18:00"}},
		{"22:00-06:00", []string{"22:00", "23:30", "00:00", "05:59"}, []string{"06:00", "12:00", "21:59"}},
		{"09:00-12:00, 18:00-22:00", []string{"10:00", "21:59"}, []string{"12:00", "17:59", "22:00"}},
	} {
		ranges, err := parseAllowedWindow(c.spec)
		if err != nil {
			t.Fatal(c.spec, err)
		}
		for _, clock := range c.in {
			if !inAllowedWindow(ranges, at(clock)) {
				t.Error(c.spec, "should allow", clock)
			}
		}
		for _, clock := range c.out {
			if inAllowedWindow(ranges, at(clock)) {
				t.Error(c.spec, "should not allow", clock)
			}
		}
	}
	for spec, message := range map[string]string{
		"9:00-10:00":   "HH:MM-HH:MM",
		"10:00":        "HH:MM-HH:MM",
		"25:00-01:00":  "Hours 00-23",
		"10:60-11:00":  "minutes 00-59",
		"10:00-10:00":  "start equals end",
		"10:00-11:00,": "Empty time range",
		strings.Repeat("01:00-02:00,", 24) + "01:00-02:00": "at most 24",
	} {
		if _, err := parseAllowedWindow(spec); err == nil || !strings.Contains(err.Error(), message) {
			t.Error(spec, err)
		}
	}
}
