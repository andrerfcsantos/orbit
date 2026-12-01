package aoc

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
	platformaoc "github.com/andrerfcsantos/orbit/internal/platform/aoc"
)

type fakeInputs struct {
	calls []core.Puzzle
	data  []byte
	err   error
}

func (f *fakeInputs) Input(_ context.Context, year, day int) ([]byte, error) {
	f.calls = append(f.calls, core.Puzzle{Year: year, Day: day})
	return f.data, f.err
}

func clock(value string) func() time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return func() time.Time { return t }
}

func TestInputDownloadsTodaysPuzzle(t *testing.T) {
	inputs := &fakeInputs{data: []byte("42\n")}
	service := Service{Inputs: inputs, Now: clock("2026-12-05T12:00:00Z")}

	input, err := service.Input(context.Background(), 0, 0)
	if err != nil {
		t.Fatalf("Input() = %v", err)
	}
	want := core.Puzzle{Year: 2026, Day: 5}
	if input.Puzzle != want || string(input.Data) != "42\n" {
		t.Errorf("Input() = %v %q, want %v", input.Puzzle, input.Data, want)
	}
	if len(inputs.calls) != 1 || inputs.calls[0] != want {
		t.Errorf("downloaded %v, want %v", inputs.calls, want)
	}
}

func TestInputDoesNotAskForAPuzzleThatCannotBeHad(t *testing.T) {
	inputs := &fakeInputs{}
	service := Service{Inputs: inputs, Now: clock("2026-12-05T12:00:00Z")}

	_, err := service.Input(context.Background(), 2025, 13)
	var invalid *core.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("Input() = %v, want an InvalidError", err)
	}
	if len(inputs.calls) != 0 {
		t.Errorf("downloaded %v", inputs.calls)
	}
}

func TestInputExplainsWhatAdventOfCodeAnswered(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		day    int
		now    string
		reason string
	}{
		{name: "a refused session", err: &platformaoc.StatusError{Code: 400}, day: 1, now: "2026-12-05T12:00:00Z", reason: "refused the session"},
		{name: "a failure", err: &platformaoc.StatusError{Code: 500}, day: 1, now: "2026-12-05T12:00:00Z", reason: "the site may be down"},
		{name: "no input", err: &platformaoc.StatusError{Code: 404}, day: 1, now: "2026-12-05T12:00:00Z", reason: "has no input for day 1 of 2026 ("},
		{name: "no input just after unlocking", err: &platformaoc.StatusError{Code: 404}, day: 5, now: "2026-12-05T05:00:10Z", reason: "by Advent of Code's clock"},
		{name: "a teapot", err: &platformaoc.StatusError{Code: 418}, day: 1, now: "2026-12-05T12:00:00Z", reason: "answered 418"},
		{name: "a network failure", err: errors.New("connection refused"), day: 1, now: "2026-12-05T12:00:00Z", reason: "connection refused"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := Service{Inputs: &fakeInputs{err: test.err}, Now: clock(test.now)}
			_, err := service.Input(context.Background(), 2026, test.day)
			if err == nil || !strings.Contains(err.Error(), test.reason) {
				t.Fatalf("Input() = %v, want it to say %q", err, test.reason)
			}
		})
	}
}

func TestInputSaysItWasStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := Service{Inputs: &fakeInputs{err: context.Canceled}, Now: clock("2026-12-05T12:00:00Z")}
	if _, err := service.Input(ctx, 2020, 1); err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Input() = %v", err)
	}
}
