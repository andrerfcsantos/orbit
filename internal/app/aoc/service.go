// Package aoc is `orb aoc`'s use case: downloading Advent of Code puzzle
// inputs.
package aoc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
	platformaoc "github.com/andrerfcsantos/orbit/internal/platform/aoc"
	"github.com/andrerfcsantos/orbit/internal/platform/logging"
	"go.uber.org/zap"
)

// Inputs downloads puzzle inputs, as the user it was given the session of.
type Inputs interface {
	Input(ctx context.Context, year, day int) ([]byte, error)
}

// Service downloads Advent of Code puzzle inputs.
type Service struct {
	Inputs Inputs
	// Now is the clock that decides today's puzzle; time.Now when nil.
	Now func() time.Time
}

// Input is a downloaded puzzle input.
type Input struct {
	Puzzle core.Puzzle
	Data   []byte
}

// Puzzle names the puzzle a year and day ask for: zero for either is the
// current one. A puzzle that does not exist or has not unlocked is a
// *core.InvalidError.
func (s Service) Puzzle(year, day int) (core.Puzzle, error) {
	return core.Resolve(year, day, s.now())
}

// Input downloads the input of the puzzle a year and day ask for, as Puzzle
// names it.
func (s Service) Input(ctx context.Context, year, day int) (Input, error) {
	puzzle, err := s.Puzzle(year, day)
	if err != nil {
		return Input{}, err
	}
	logging.AddFields(ctx,
		zap.Int("aoc.year", puzzle.Year),
		zap.Int("aoc.day", puzzle.Day),
		zap.Bool("aoc.today", year == 0 && day == 0),
	)
	if s.Inputs == nil {
		return Input{}, errors.New("no client to download the input with")
	}

	data, err := s.Inputs.Input(ctx, puzzle.Year, puzzle.Day)
	if err != nil {
		return Input{}, explain(ctx, puzzle, s.now(), err)
	}
	logging.AddFields(ctx, zap.Int("aoc.input.bytes", len(data)))
	logging.Summarize(ctx, fmt.Sprintf("downloaded the input of %s, %d bytes", puzzle, len(data)))
	return Input{Puzzle: puzzle, Data: data}, nil
}

// explain says what a failed download means for the user.
func explain(ctx context.Context, puzzle core.Puzzle, now time.Time, err error) error {
	var status *platformaoc.StatusError
	if errors.As(err, &status) {
		logging.AddFields(ctx, zap.Int("aoc.http.status", status.Code))
		switch status.Code {
		case 400, 401, 403:
			return fmt.Errorf("Advent of Code refused the session (%w): it may have expired. "+
				"Log in at adventofcode.com and copy the session cookie again", err)
		case 500:
			// An expired session is at times a 500, as is an outage.
			return fmt.Errorf("Advent of Code failed (%w): the session may have expired, "+
				"or the site may be down. If it persists, log in at adventofcode.com and copy "+
				"the session cookie again", err)
		case 404:
			if now.Sub(puzzle.Unlocks()) < time.Minute {
				return fmt.Errorf("Advent of Code has no input for %s yet (%w): it unlocks at "+
					"midnight US Eastern by Advent of Code's clock, which may be behind this one", puzzle, err)
			}
			return fmt.Errorf("Advent of Code has no input for %s (%w)", puzzle, err)
		}
		return fmt.Errorf("downloading the input of %s: %w", puzzle, err)
	}
	if ctx.Err() != nil {
		return fmt.Errorf("stopped downloading the input of %s", puzzle)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("Advent of Code took too long to answer for the input of %s", puzzle)
	}
	return fmt.Errorf("downloading the input of %s: %w", puzzle, err)
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
