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

func TestInputExplainsARefusedSession(t *testing.T) {
	inputs := &fakeInputs{err: &platformaoc.StatusError{Code: 400}}
	service := Service{Inputs: inputs, Now: clock("2026-12-05T12:00:00Z")}

	_, err := service.Input(context.Background(), 2020, 1)
	if err == nil || !strings.Contains(err.Error(), "refused the session") {
		t.Fatalf("Input() = %v, want it to say the session was refused", err)
	}
}
