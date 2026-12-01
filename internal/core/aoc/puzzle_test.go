package aoc

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func at(value string) time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return t
}

func TestDays(t *testing.T) {
	for year, want := range map[int]int{2015: 25, 2024: 25, 2025: 12, 2026: 12} {
		if got := Days(year); got != want {
			t.Errorf("Days(%d) = %d, want %d", year, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name      string
		year, day int
		now       string
		want      Puzzle
		invalid   string
	}{
		{name: "today", now: "2026-12-05T12:00:00Z", want: Puzzle{2026, 5}},
		// 03:00 UTC on the 5th is still the 4th in New York.
		{name: "today is the US Eastern day", now: "2026-12-05T03:00:00Z", want: Puzzle{2026, 4}},
		{name: "the first puzzle unlocks at midnight Eastern", now: "2026-12-01T05:00:00Z", want: Puzzle{2026, 1}},
		{name: "no puzzle before the event", now: "2026-11-30T12:00:00Z", invalid: "no Advent of Code puzzle today"},
		{name: "no puzzle after the last day", now: "2026-12-13T12:00:00Z", invalid: "the year for an event before 2026"},
		{name: "this event's year alone is today", year: 2026, now: "2026-12-05T12:00:00Z", want: Puzzle{2026, 5}},
		{name: "this event's year alone after its last day", year: 2026, now: "2026-12-13T12:00:00Z", invalid: "give the day"},
		{name: "a day of this event", day: 3, now: "2026-12-05T12:00:00Z", want: Puzzle{2026, 3}},
		{name: "a day of last event before December", day: 3, now: "2027-03-01T12:00:00Z", want: Puzzle{2026, 3}},
		{name: "a day of an earlier event", year: 2019, day: 25, now: "2026-12-05T12:00:00Z", want: Puzzle{2019, 25}},
		{name: "a year with no day", year: 2019, now: "2026-12-05T12:00:00Z", invalid: "give the day"},
		{name: "before the first event", year: 2014, day: 1, now: "2026-12-05T12:00:00Z", invalid: "started in 2015"},
		{name: "past the last day of a long event", year: 2024, day: 26, now: "2026-12-05T12:00:00Z", invalid: "days 1 to 25"},
		{name: "past the last day of a short event", year: 2025, day: 13, now: "2026-12-05T12:00:00Z", invalid: "days 1 to 12"},
		{name: "a negative day", day: -1, now: "2026-12-05T12:00:00Z", invalid: "days 1 to 12"},
		{name: "a day not unlocked yet", day: 6, now: "2026-12-05T12:00:00Z", invalid: "unlocks 2026-12-06 00:00 EST"},
		{name: "an event not started", year: 2027, day: 1, now: "2026-12-05T12:00:00Z", invalid: "has not unlocked yet"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Resolve(test.year, test.day, at(test.now))
			if test.invalid != "" {
				var invalid *InvalidError
				if !errors.As(err, &invalid) || !strings.Contains(err.Error(), test.invalid) {
					t.Fatalf("Resolve() = %v, %v; want an InvalidError saying %q", got, err, test.invalid)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("Resolve() = %v, %v; want %v", got, err, test.want)
			}
		})
	}
}

func TestCurrentYear(t *testing.T) {
	for now, want := range map[string]int{
		"2026-12-01T05:00:00Z": 2026,
		"2026-12-01T04:59:59Z": 2025, // still November 30 in New York
		"2027-01-01T03:00:00Z": 2026, // still December 31 in New York
		"2026-07-01T00:00:00Z": 2025,
	} {
		if got := CurrentYear(at(now)); got != want {
			t.Errorf("CurrentYear(%s) = %d, want %d", now, got, want)
		}
	}
}
