package aoc

import (
	"bytes"
	"strings"
	"testing"
	"time"

	appaoc "github.com/andrerfcsantos/orbit/internal/app/aoc"
	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
)

var now = time.Date(2026, time.December, 2, 12, 0, 0, 0, time.Local)

func TestRenderSubmissionShowsTheReplyAndWhatItRulesOut(t *testing.T) {
	reply := core.Reply{Verdict: core.TooLow, Wait: time.Minute, Article: core.Article{
		{{Text: "That's not the right answer; your answer is too low. "},
			{Text: "[Return to Day 2]", Link: "https://adventofcode.com/2026/day/2"}},
	}}
	entry := core.Entry{Key: core.Key{Year: 2026, Day: 2, Part: 1}}
	entry.Record("3000", core.Reply{Verdict: core.TooHigh}, now.Add(-time.Hour))
	entry.Record("1458", reply, now)

	var out bytes.Buffer
	sub := appaoc.Submission{Puzzle: core.Puzzle{Year: 2026, Day: 2}, Part: 1, Answer: "1458", Reply: &reply, Entry: entry}
	if err := RenderSubmission(&out, sub, now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	want := `Advent of Code 2026 · day 2 · part 1 · 1458

That's not the right answer; your answer is too low. [Return to Day 2]

✗ 1458 is too low.
  The answer is above 1458 and below 3000.
  Advent of Code takes another answer at 12:01:00, in 58s.
`
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestRenderSubmissionSaysWhyAnAnswerWasNotSent(t *testing.T) {
	entry := core.Entry{Key: core.Key{Year: 2026, Day: 2, Part: 2}}
	entry.Record("10", core.Reply{Verdict: core.TooHigh}, now.Add(-time.Hour))
	var out bytes.Buffer
	sub := appaoc.Submission{Puzzle: core.Puzzle{Year: 2026, Day: 2}, Part: 2, Answer: "12",
		Refusal: entry.Check("12", now), Entry: entry}
	if err := RenderSubmission(&out, sub, now); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"✗ Not sent: 12 can't be right, since 10 was too high", "The answer is below 10.", "--force"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("lacks %q:\n%s", want, out.String())
		}
	}
}

func TestRenderDropsControlCharacters(t *testing.T) {
	var out bytes.Buffer
	article := core.Article{{{Text: "evil\x1b]52;c;bad\x07 text"}}}
	reply := core.Reply{Verdict: core.Unknown, Article: article}
	sub := appaoc.Submission{Puzzle: core.Puzzle{Year: 2026, Day: 2}, Part: 1, Answer: "1\x1b[2J", Reply: &reply}
	if err := RenderSubmission(&out, sub, now); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(out.String(), "\x1b\x07") {
		t.Fatalf("control characters reached the terminal: %q", out.String())
	}
}

func TestWait(t *testing.T) {
	for d, want := range map[time.Duration]string{
		23 * time.Second:                    "23s",
		time.Minute + 2*time.Second:         "1m 2s",
		5 * time.Minute:                     "5m",
		time.Hour + 30*time.Second:          "1h 30s",
		200 * time.Millisecond:              "1s",
		time.Minute + 1500*time.Millisecond: "1m 2s",
	} {
		if got := wait(d); got != want {
			t.Errorf("wait(%s) = %q, want %q", d, got, want)
		}
	}
}

func TestALinkWithAControlCharacterIsNotALink(t *testing.T) {
	p := palette{links: true}
	if link, _ := spanStyle(p, core.Span{Text: "x", Link: "https://adventofcode.com/2026"}).GetHyperlink(); link == "" {
		t.Fatal("a plain link is not a link")
	}
	if link, _ := spanStyle(p, core.Span{Text: "x", Link: "https://adventofcode.com/?q=\u009b2J"}).GetHyperlink(); link != "" {
		t.Fatalf("a link with a control character became %q", link)
	}
}

func TestNoForceHintForAPartSolved(t *testing.T) {
	entry := core.Entry{Key: core.Key{Year: 2026, Day: 2, Part: 1}}
	entry.Record("7", core.Reply{Verdict: core.Right}, now)
	var out bytes.Buffer
	sub := appaoc.Submission{Puzzle: core.Puzzle{Year: 2026, Day: 2}, Part: 1, Answer: "8",
		Refusal: entry.Check("8", now), Entry: entry}
	if err := RenderSubmission(&out, sub, now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "the right answer to part 1 is 7") || strings.Contains(out.String(), "--force") {
		t.Fatalf("got:\n%s", out.String())
	}
}

func TestTheLastDaysPartTwoMayNotBeOpen(t *testing.T) {
	reply := core.Reply{Verdict: core.WrongLevel}
	var out bytes.Buffer
	sub := appaoc.Submission{Puzzle: core.Puzzle{Year: 2025, Day: 12}, Part: 2, Answer: "0", Reply: &reply,
		Entry: core.Entry{Key: core.Key{Year: 2025, Day: 12, Part: 2}}}
	if err := RenderSubmission(&out, sub, now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "every other star") {
		t.Fatalf("got:\n%s", out.String())
	}
}
