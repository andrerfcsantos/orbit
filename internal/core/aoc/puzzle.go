// Package aoc is Advent of Code's calendar, which puzzles each event has and
// when each unlocks, and its answers: what a reply to one says, and what the
// replies so far rule out.
package aoc

import (
	"fmt"
	"time"
)

// FirstYear is the year of the first Advent of Code.
const FirstYear = 2015

// ShortEventsFrom is the first year with 12 puzzles rather than 25.
const ShortEventsFrom = 2025

// unlockZone is the zone puzzles unlock at midnight in: US Eastern, which is
// always on standard time in December. A fixed offset needs no time zone database,
// which Windows may not have.
var unlockZone = time.FixedZone("EST", -5*60*60)

// Days returns how many puzzles an event has: one a day from December 1.
func Days(year int) int {
	if year >= ShortEventsFrom {
		return 12
	}
	return 25
}

// Puzzle is one day of one event.
type Puzzle struct {
	Year int
	Day  int
}

func (p Puzzle) String() string {
	return fmt.Sprintf("day %d of %d", p.Day, p.Year)
}

// Unlocks returns when the puzzle is released.
func (p Puzzle) Unlocks() time.Time {
	return time.Date(p.Year, time.December, p.Day, 0, 0, 0, 0, unlockZone)
}

// CurrentYear returns the year of the latest event to have started: this year's
// in December, last year's before then.
func CurrentYear(now time.Time) int {
	local := now.In(unlockZone)
	if local.Month() == time.December {
		return local.Year()
	}
	return local.Year() - 1
}

// Today returns the puzzle released today, if the event is running.
func Today(now time.Time) (Puzzle, bool) {
	local := now.In(unlockZone)
	if local.Month() != time.December || local.Day() > Days(local.Year()) {
		return Puzzle{}, false
	}
	return Puzzle{Year: local.Year(), Day: local.Day()}, true
}

// InvalidError says why a year and day name no puzzle that can be had.
type InvalidError struct {
	Reason string
}

func (e *InvalidError) Error() string { return e.Reason }

func invalid(format string, args ...any) error {
	return &InvalidError{Reason: fmt.Sprintf(format, args...)}
}

// Resolve names the puzzle a year and day ask for, at now. A zero year is the
// current event's. A zero day is today's puzzle, when the year is zero or
// today's. A puzzle that does not exist or has not unlocked yet is an
// InvalidError.
func Resolve(year, day int, now time.Time) (Puzzle, error) {
	if day == 0 {
		today, ok := Today(now)
		switch {
		case ok && (year == 0 || year == today.Year):
			return today, nil
		case year != 0:
			return Puzzle{}, invalid("give the day of the puzzle too")
		}
		return Puzzle{}, invalid("there is no Advent of Code puzzle today: give the day, and the year "+
			"for an event before %d", CurrentYear(now))
	}
	if year == 0 {
		year = CurrentYear(now)
	}

	puzzle := Puzzle{Year: year, Day: day}
	switch {
	case year < FirstYear:
		return Puzzle{}, invalid("Advent of Code started in %d, so there is no %d", FirstYear, year)
	case day < 1 || day > Days(year):
		return Puzzle{}, invalid("Advent of Code %d has puzzles for days 1 to %d", year, Days(year))
	case now.Before(puzzle.Unlocks()):
		return Puzzle{}, invalid("%s has not unlocked yet: it unlocks %s",
			puzzle, puzzle.Unlocks().Format("2006-01-02 15:04 MST"))
	}
	return puzzle, nil
}
