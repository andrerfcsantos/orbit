package aoc

import (
	"context"
	"errors"
	"testing"
	"time"

	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
	platformaoc "github.com/andrerfcsantos/orbit/internal/platform/aoc"
)

type sent struct {
	puzzle core.Puzzle
	part   int
	answer string
}

// fakeAnswers replies to each answer with the next of its replies.
type fakeAnswers struct {
	replies []string
	sent    []sent
}

func (f *fakeAnswers) Answer(_ context.Context, year, day, part int, answer string) (core.Article, error) {
	f.sent = append(f.sent, sent{core.Puzzle{Year: year, Day: day}, part, answer})
	text := f.replies[0]
	f.replies = f.replies[1:]
	return core.Article{{{Text: text}}}, nil
}

type memCache struct {
	cache   core.Cache
	loadErr error
	saveErr error
}

func (m *memCache) Load() (core.Cache, error) { return m.cache, m.loadErr }
func (m *memCache) Clear() error {
	m.cache, m.loadErr = core.Cache{}, nil
	return nil
}

func (m *memCache) Save(c core.Cache) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	m.cache = c
	return nil
}

const (
	tooLow  = "That's not the right answer; your answer is too low.  Please wait one minute before trying again."
	tooHigh = "That's not the right answer; your answer is too high.  Please wait one minute before trying again."
	right   = "That's the right answer!  You are one gold star closer."
)

func TestSubmitRecordsTheReplyAndRulesOutWhatItSays(t *testing.T) {
	now := time.Date(2026, time.December, 2, 12, 0, 0, 0, time.UTC)
	answers := &fakeAnswers{replies: []string{tooLow, tooHigh, right}}
	cache := &memCache{}
	service := Service{Answers: answers, Cache: cache, Now: func() time.Time { return now }}
	input := []byte("1\n2\n3\n")
	submit := func(answer string) Submission {
		t.Helper()
		sub, err := service.Submit(context.Background(), Answer{Day: 2, Answer: answer, Input: input})
		if err != nil {
			t.Fatalf("Submit(%s) = %v", answer, err)
		}
		return sub
	}

	if sub := submit("100"); sub.Reply == nil || sub.Reply.Verdict != core.TooLow || sub.Part != 1 {
		t.Fatalf("first answer: %+v", sub)
	}
	// Within the minute, nothing is sent.
	if sub := submit("200"); sub.Refusal == nil || sub.Refusal.Reason != core.Wait {
		t.Fatalf("an answer within the wait: %+v", sub)
	}
	now = now.Add(time.Minute)
	if sub := submit("90"); sub.Refusal == nil || sub.Refusal.Reason != core.NotAbove {
		t.Fatalf("an answer below a low one: %+v", sub)
	}
	if sub := submit("300"); sub.Reply == nil || sub.Reply.Verdict != core.TooHigh {
		t.Fatalf("third answer: %+v", sub)
	}
	now = now.Add(time.Minute)
	sub := submit(" 250 ")
	if !sub.Done() || sub.Answer != "250" {
		t.Fatalf("the right answer: %+v", sub)
	}
	if len(answers.sent) != 3 {
		t.Fatalf("sent %v, want 3 answers", answers.sent)
	}

	// Part one is solved, so the next answer is part two's.
	answers.replies = []string{tooLow}
	if sub := submit("5"); sub.Part != 2 || sub.Reply.Verdict != core.TooLow {
		t.Fatalf("part two: %+v", sub)
	}
	// An answer to part one, again, is not sent.
	sub, err := service.Submit(context.Background(), Answer{Day: 2, Part: 1, Answer: "250", Input: input})
	if err != nil || !sub.Done() || sub.Refusal == nil || sub.Refusal.Reason != core.AlreadyRight {
		t.Fatalf("part one again: %+v, %v", sub, err)
	}
	// Another input is another user's: nothing is known of it.
	answers.replies = []string{tooHigh}
	sub, err = service.Submit(context.Background(), Answer{Day: 2, Answer: "90", Input: []byte("4\n")})
	if err != nil || sub.Part != 1 || sub.Reply == nil {
		t.Fatalf("another input: %+v, %v", sub, err)
	}
	// --force sends what the cache rules out.
	now = now.Add(time.Hour)
	answers.replies = []string{tooLow}
	sub, err = service.Submit(context.Background(), Answer{Day: 2, Part: 1, Answer: "90", Input: input, Force: true})
	if err != nil || sub.Reply == nil {
		t.Fatalf("forced: %+v, %v", sub, err)
	}
}

func TestSubmitDownloadsTheInputWhenNotGiven(t *testing.T) {
	now := time.Date(2026, time.December, 2, 12, 0, 0, 0, time.UTC)
	inputs := &fakeInputs{data: []byte("1\n2\n")}
	service := Service{Inputs: inputs, Answers: &fakeAnswers{replies: []string{right}}, Cache: &memCache{},
		Now: func() time.Time { return now }}
	sub, err := service.Submit(context.Background(), Answer{Answer: "3"})
	if err != nil || !sub.Done() {
		t.Fatalf("Submit() = %+v, %v", sub, err)
	}
	if len(inputs.calls) != 1 || sub.Input != core.InputID([]byte("1\n2\n")) {
		t.Fatalf("downloaded %v, input %s", inputs.calls, sub.Input)
	}
}

func TestSubmitShowsTheReplyItCouldNotKeep(t *testing.T) {
	now := time.Date(2026, time.December, 2, 12, 0, 0, 0, time.UTC)
	service := Service{Answers: &fakeAnswers{replies: []string{tooLow}},
		Cache: &memCache{saveErr: errors.New("disk full")}, Now: func() time.Time { return now }}
	sub, err := service.Submit(context.Background(), Answer{Day: 2, Answer: "3", Input: []byte("x")})
	if err != nil || sub.Reply == nil || sub.Unsaved == nil {
		t.Fatalf("Submit() = %+v, %v", sub, err)
	}
	if sub.Entry.Bounds().Above == nil {
		t.Errorf("the entry shown doesn't hold the reply: %+v", sub.Entry)
	}
}

func TestSubmitRefusesWhatCantBeAnAnswer(t *testing.T) {
	now := time.Date(2026, time.December, 2, 12, 0, 0, 0, time.UTC)
	answers := &fakeAnswers{}
	service := Service{Answers: answers, Cache: &memCache{}, Now: func() time.Time { return now }}
	for _, a := range []Answer{
		{Day: 2, Answer: "", Input: []byte("x")},
		{Day: 2, Part: 3, Answer: "1", Input: []byte("x")},
		{Day: 3, Answer: "1", Input: []byte("x")},
	} {
		var invalid *core.InvalidError
		if _, err := service.Submit(context.Background(), a); !errors.As(err, &invalid) {
			t.Errorf("Submit(%+v) = %v, want an InvalidError", a, err)
		}
	}
	if len(answers.sent) != 0 {
		t.Fatalf("sent %v", answers.sent)
	}
}

func TestForgetRemovesWhatTheFilterSelects(t *testing.T) {
	cache := &memCache{}
	for _, day := range []int{1, 2} {
		cache.cache.Put(core.Entry{Key: core.Key{Year: 2026, Day: day, Part: 1, Input: "a"}})
	}
	service := Service{Cache: cache}
	if f, err := service.Forget(context.Background(), core.Filter{Year: 2026, Day: 2}); err != nil || f.Parts != 1 || f.Unreadable {
		t.Fatalf("Forget(day 2) = %+v, %v", f, err)
	}
	if entries, _ := service.Cached(context.Background(), core.Filter{}); len(entries) != 1 || entries[0].Day != 1 {
		t.Fatalf("left %+v", entries)
	}
	// Everything is forgotten even when the cache can't be read.
	cache.loadErr = platformaoc.ErrNewerCache
	if f, err := service.Forget(context.Background(), core.Filter{}); err != nil || !f.Unreadable || !f.Newer {
		t.Fatalf("Forget(a newer cache) = %+v, %v", f, err)
	}
	cache.loadErr = errors.New("broken")
	if _, err := service.Forget(context.Background(), core.Filter{Day: 1}); err == nil {
		t.Fatal("Forget(day 1) of a broken cache succeeded")
	}
	if f, err := service.Forget(context.Background(), core.Filter{}); err != nil || !f.Unreadable {
		t.Fatalf("Forget(everything) = %+v, %v", f, err)
	}
}

// flakyCache reads once, then fails.
type flakyCache struct {
	memCache
	loads int
}

func (f *flakyCache) Load() (core.Cache, error) {
	f.loads++
	if f.loads > 1 {
		return core.Cache{}, errors.New("gone")
	}
	return f.cache, nil
}

func TestSubmitReadsTheReplyAgainstTheCacheItHadWhenItCantReadItAgain(t *testing.T) {
	now := time.Date(2026, time.December, 2, 12, 0, 0, 0, time.UTC)
	input := []byte("x")
	cache := &flakyCache{}
	cache.cache.Record(core.Key{Year: 2026, Day: 2, Part: 1, Input: core.InputID(input)}, "1", core.Reply{Verdict: core.Right}, now)
	service := Service{Answers: &fakeAnswers{replies: []string{"You don't seem to be solving the right level.  Did you already complete it?"}},
		Cache: cache, Now: func() time.Time { return now }}
	sub, err := service.Submit(context.Background(), Answer{Day: 2, Answer: "2", Input: input})
	if err != nil || sub.Unsaved == nil || sub.Part != 2 || !sub.Entry.Solved {
		t.Fatalf("Submit() = %+v, %v; want part 2 taken as solved, unsaved", sub, err)
	}
}
