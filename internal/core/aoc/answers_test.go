package aoc

import (
	"errors"
	"testing"
	"time"
)

var start = time.Date(2026, time.December, 2, 12, 0, 0, 0, time.UTC)

func reply(v Verdict, wait time.Duration) Reply { return Reply{Verdict: v, Wait: wait} }

func TestReadReplyReadsEachVerdict(t *testing.T) {
	tests := []struct {
		text    string
		verdict Verdict
		wait    time.Duration
	}{
		{"That's the right answer!  You are one gold star closer to collecting the present supplies. [Continue to Part Two]", Right, 0},
		{"That's not the right answer; your answer is too high.  If you're stuck, make sure you're using the full input data.  Please wait one minute before trying again. [Return to Day 2]", TooHigh, time.Minute},
		{"That's not the right answer; your answer is too low.  Please wait one minute before trying again.", TooLow, time.Minute},
		{"That's not the right answer.  Because you have guessed incorrectly 4 times on this puzzle, please wait 5 minutes before trying again.", Wrong, 5 * time.Minute},
		{"That's not the right answer.  Curiously, it's the right answer for someone else.  Please wait one minute before trying again.", Wrong, time.Minute},
		{"You gave an answer too recently; you have to wait after submitting an answer before trying again.  You have 1m 2s left to wait.", TooSoon, time.Minute + 2*time.Second},
		{"You gave an answer too recently; you have to wait after submitting an answer before trying again.  You have 23s left to wait.", TooSoon, 23 * time.Second},
		{"You don't seem to be solving the right level.  Did you already complete it?", WrongLevel, 0},
		{"Congratulations!  You've finished every puzzle in Advent of Code 2025!  I hope you had as much fun solving them as I had making them for you.", Right, 0},
		{"Congratulations!  You’ve finished every puzzle in Advent of Code 2025!", Right, 0},
		{"Something else entirely.", Unknown, 0},
	}
	for _, test := range tests {
		got := ReadReply(Article{{{Text: test.text}}})
		if got.Verdict != test.verdict || got.Wait != test.wait {
			t.Errorf("ReadReply(%q) = %s, %s; want %s, %s", test.text, got.Verdict, got.Wait, test.verdict, test.wait)
		}
	}
}

func TestBoundsComeFromTheHints(t *testing.T) {
	e := Entry{Key: Key{Part: 1}}
	e.Record("100", reply(TooLow, time.Minute), start)
	e.Record("500", reply(TooHigh, time.Minute), start)
	e.Record("150", reply(TooLow, time.Minute), start)
	e.Record("120", reply(TooLow, time.Minute), start)
	e.Record("400", reply(TooHigh, time.Minute), start)
	e.Record("abc", reply(Wrong, time.Minute), start)

	b := e.Bounds()
	if b.Above.String() != "150" || b.Below.String() != "400" {
		t.Fatalf("Bounds() = %v, %v; want 150, 400", b.Above, b.Below)
	}
}

func TestCheckRulesOutWhatTheRepliesSay(t *testing.T) {
	e := Entry{Key: Key{Part: 1}}
	e.Record("100", reply(TooLow, time.Minute), start)
	e.Record("500", reply(TooHigh, time.Minute), start)
	e.Record("300", reply(Wrong, 5*time.Minute), start)
	later := start.Add(time.Hour)

	tests := []struct {
		answer  string
		reason  RefusalReason
		because string
	}{
		{"99", NotAbove, "100"},
		{"100", Repeated, "100"},
		{"300", Repeated, "300"},
		{"0100", NotAbove, "100"},
		{"500", Repeated, "500"},
		{"501", NotBelow, "500"},
		{"123456789012345678901234567890", NotBelow, "500"},
		{"-4", NotAbove, "100"},
	}
	for _, test := range tests {
		r := e.Check(test.answer, later)
		if r == nil || r.Reason != test.reason || r.Because.Answer != test.because {
			t.Errorf("Check(%q) = %+v, want %s because of %s", test.answer, r, test.reason, test.because)
		}
	}
	for _, ok := range []string{"101", "499", "250", "+300", "0300", "a word"} {
		if r := e.Check(ok, later); r != nil {
			t.Errorf("Check(%q) = %+v, want nothing against it", ok, r)
		}
	}
}

func TestCheckDoesNotTakeAPaddedAnswerForAnother(t *testing.T) {
	// 005 is wrong when the answer is 5: that doesn't make 5 wrong.
	e := Entry{Key: Key{Part: 1}}
	e.Record("005", reply(Wrong, time.Minute), start)
	if r := e.Check("5", start.Add(time.Hour)); r != nil {
		t.Fatalf("Check(5) = %+v, want it sent", r)
	}
}

func TestCheckWaitsAsAsked(t *testing.T) {
	e := Entry{Key: Key{Part: 1}}
	e.Record("100", reply(TooLow, 5*time.Minute), start)

	r := e.Check("200", start.Add(4*time.Minute))
	if r == nil || r.Reason != Wait || !r.RetryAt.Equal(start.Add(5*time.Minute)) {
		t.Fatalf("Check() = %+v, want a wait until %s", r, start.Add(5*time.Minute))
	}
	if r := e.Check("200", start.Add(5*time.Minute)); r != nil {
		t.Fatalf("Check() once the wait is over = %+v", r)
	}

	// Too soon says how much is left of the wait.
	e.Record("200", reply(TooSoon, 23*time.Second), start.Add(time.Minute))
	if len(e.Attempts) != 1 || !e.RetryAt.Equal(start.Add(time.Minute+23*time.Second)) {
		t.Fatalf("after too soon: %d attempts, retry at %s", len(e.Attempts), e.RetryAt)
	}
}

func TestCheckKnowsTheRightAnswer(t *testing.T) {
	e := Entry{Key: Key{Part: 1}}
	e.Record("100", reply(TooLow, time.Minute), start)
	e.Record("1458", reply(Right, 0), start.Add(time.Minute))
	if !e.Solved || e.Answer != "1458" || !e.RetryAt.IsZero() {
		t.Fatalf("entry = %+v", e)
	}
	if r := e.Check("1458", start); r == nil || r.Reason != AlreadyRight {
		t.Errorf("Check(right) = %+v", r)
	}
	if r := e.Check("01458", start); r == nil || r.Reason != NotTheAnswer {
		t.Errorf("Check(right, padded) = %+v", r)
	}
	if r := e.Check("1459", start); r == nil || r.Reason != NotTheAnswer || r.Because.Answer != "1458" {
		t.Errorf("Check(wrong) = %+v", r)
	}
}

func TestWrongLevelSolvesPartOneOnly(t *testing.T) {
	one := Entry{Key: Key{Part: 1}}
	one.Record("1", reply(WrongLevel, 0), start)
	two := Entry{Key: Key{Part: 2}}
	two.Record("1", reply(WrongLevel, 0), start)
	if !one.Solved || two.Solved || len(one.Attempts) != 0 {
		t.Fatalf("part one %+v, part two %+v", one, two)
	}
}

func TestCacheKeysByInput(t *testing.T) {
	puzzle := Puzzle{Year: 2026, Day: 2}
	mine, theirs := InputID([]byte("1\n2\n")), InputID([]byte("3\n4\n"))
	if mine == theirs || InputID([]byte("1\r\n2\r\n\n")) != mine {
		t.Fatalf("InputID: %s %s %s", mine, theirs, InputID([]byte("1\r\n2\r\n\n")))
	}

	var c Cache
	e := c.Entry(Key{Year: 2026, Day: 2, Part: 1, Input: mine})
	e.Record("7", reply(Right, 0), start)
	c.Put(e)

	if c.NextPart(puzzle, mine, "") != 2 || c.NextPart(puzzle, theirs, "") != 1 {
		t.Errorf("NextPart: mine %d, theirs %d", c.NextPart(puzzle, mine, ""), c.NextPart(puzzle, theirs, ""))
	}
	if r := c.Entry(Key{Year: 2026, Day: 2, Part: 1, Input: theirs}).Check("8", start); r != nil {
		t.Errorf("another input's answer was ruled out: %+v", r)
	}
	if n := c.Remove(Filter{Year: 2026, Day: 3}); n != 0 || len(c.Entries) != 1 {
		t.Errorf("Remove(day 3) = %d", n)
	}
	if n := c.Remove(Filter{Year: 2026}); n != 1 || len(c.Entries) != 0 {
		t.Errorf("Remove(2026) = %d", n)
	}
}

func TestCleanAnswer(t *testing.T) {
	if got, err := CleanAnswer("  1458\n"); err != nil || got != "1458" {
		t.Errorf("CleanAnswer = %q, %v", got, err)
	}
	for _, bad := range []string{"", "  ", "1\n2"} {
		var invalid *InvalidError
		if _, err := CleanAnswer(bad); !errors.As(err, &invalid) {
			t.Errorf("CleanAnswer(%q) = %v, want an InvalidError", bad, err)
		}
	}
}

func TestCheckKeepsPartOnesAnswerFromAGuessedPartTwo(t *testing.T) {
	var c Cache
	one := Key{Year: 2026, Day: 2, Part: 1, Input: "a"}
	two := Key{Year: 2026, Day: 2, Part: 2, Input: "a"}
	c.Record(one, "1458", reply(Right, 0), start)

	if r := c.Check(two, "1458", start, true, false); r == nil || r.Reason != PartOneAnswer || r.Because.Answer != "1458" {
		t.Fatalf("Check(guessed part 2, part 1's answer) = %+v", r)
	}
	// Given --part 2, it is sent: part two's answer can be part one's.
	if r := c.Check(two, "1458", start, false, false); r != nil {
		t.Fatalf("Check(part 2, part 1's answer) = %+v", r)
	}
	if r := c.Check(two, "99", start, true, false); r != nil {
		t.Fatalf("Check(guessed part 2, another answer) = %+v", r)
	}
}

func TestPartTwoRightSolvesPartOne(t *testing.T) {
	var c Cache
	two := Key{Year: 2026, Day: 2, Part: 2, Input: "a"}
	c.Record(two, "7", reply(TooLow, time.Minute), start)
	if c.NextPart(Puzzle{Year: 2026, Day: 2}, "a", "") != 1 {
		t.Fatal("a wrong part 2 answer solved part 1")
	}
	entry := c.Record(two, "8", reply(Right, 0), start.Add(time.Minute))
	if !entry.Solved || entry.Answer != "8" {
		t.Fatalf("part 2 = %+v", entry)
	}
	one := c.Entry(Key{Year: 2026, Day: 2, Part: 1, Input: "a"})
	if !one.Solved || one.Answer != "" || c.NextPart(Puzzle{Year: 2026, Day: 2}, "a", "") != 2 {
		t.Fatalf("part 1 = %+v", one)
	}
}

func TestForceKeepsPartOnesAnswerFromAGuessedPartTwo(t *testing.T) {
	var c Cache
	one := Key{Year: 2026, Day: 2, Part: 1, Input: "a"}
	two := Key{Year: 2026, Day: 2, Part: 2, Input: "a"}
	c.Record(one, "1458", reply(Right, 0), start)
	c.Record(two, "10", reply(TooHigh, time.Minute), start)

	if r := c.Check(two, "1458", start, true, true); r == nil || r.Reason != PartOneAnswer {
		t.Fatalf("Check(guessed, forced) = %+v, want part 1's answer kept back", r)
	}
	// What force is for: an answer the cache rules out, to a part given.
	if r := c.Check(two, "20", start, false, true); r != nil {
		t.Fatalf("Check(forced) = %+v", r)
	}
}

func TestAnAnswerRightForBothPartsIsRightAgain(t *testing.T) {
	var c Cache
	one := Key{Year: 2026, Day: 2, Part: 1, Input: "a"}
	two := Key{Year: 2026, Day: 2, Part: 2, Input: "a"}
	c.Record(one, "7", reply(Right, 0), start)
	c.Record(two, "7", reply(Right, 0), start)
	if r := c.Check(two, "7", start, true, false); r == nil || r.Reason != AlreadyRight {
		t.Fatalf("Check() = %+v, want already right", r)
	}
}

func TestNextPartIsPartOneForItsAnswerOnceBothAreSolved(t *testing.T) {
	var c Cache
	puzzle := Puzzle{Year: 2026, Day: 2}
	c.Record(Key{Year: 2026, Day: 2, Part: 1, Input: "a"}, "1458", reply(Right, 0), start)
	if got := c.NextPart(puzzle, "a", "1458"); got != 2 {
		t.Fatalf("NextPart(part 1's answer, part 2 unsolved) = %d, want 2, for the guard", got)
	}
	c.Record(Key{Year: 2026, Day: 2, Part: 2, Input: "a"}, "99", reply(Right, 0), start)
	if got := c.NextPart(puzzle, "a", "1458"); got != 1 {
		t.Fatalf("NextPart(part 1's answer, both solved) = %d, want 1", got)
	}
	if got := c.NextPart(puzzle, "a", "99"); got != 2 {
		t.Fatalf("NextPart(part 2's answer) = %d, want 2", got)
	}
}

func TestPartTwoAtTheWrongLevelIsSolvedOncePartOneIs(t *testing.T) {
	var c Cache
	one := Key{Year: 2026, Day: 2, Part: 1, Input: "a"}
	two := Key{Year: 2026, Day: 2, Part: 2, Input: "a"}
	// Part one may be locked yet: nothing is known.
	if e := c.Record(two, "5", reply(WrongLevel, 0), start); e.Solved {
		t.Fatalf("part 2 = %+v, with part 1 unknown", e)
	}
	c.Record(one, "4", reply(WrongLevel, 0), start)
	if e := c.Record(two, "5", reply(WrongLevel, 0), start); !e.Solved || e.Answer != "" {
		t.Fatalf("part 2 = %+v", e)
	}
	if r := c.Check(two, "6", start, false, false); r == nil || r.Reason != Solved {
		t.Fatalf("Check(a solved part) = %+v", r)
	}
	if r := c.Check(two, "6", start, false, true); r != nil {
		t.Fatalf("Check(a solved part, forced) = %+v", r)
	}
}

func TestTheLastDaysPartTwoAtTheWrongLevelMayBeLocked(t *testing.T) {
	var c Cache
	one := Key{Year: 2026, Day: 12, Part: 1, Input: "a"}
	two := Key{Year: 2026, Day: 12, Part: 2, Input: "a"}
	c.Record(one, "4", reply(Right, 0), start)
	if e := c.Record(two, "0", reply(WrongLevel, 0), start); e.Solved {
		t.Fatalf("the last day's part 2 = %+v, want it not taken as solved", e)
	}
	if r := c.Check(two, "1", start, false, false); r != nil {
		t.Fatalf("Check() = %+v, want it sent", r)
	}
}

func TestNextPartIsPartOneForItsAnswerOncePartTwoIsSolvedElsewhere(t *testing.T) {
	var c Cache
	puzzle := Puzzle{Year: 2026, Day: 2}
	c.Record(Key{Year: 2026, Day: 2, Part: 1, Input: "a"}, "1458", reply(Right, 0), start)
	c.Record(Key{Year: 2026, Day: 2, Part: 2, Input: "a"}, "x", reply(WrongLevel, 0), start)
	if got := c.NextPart(puzzle, "a", "1458"); got != 1 {
		t.Fatalf("NextPart(part 1's answer, part 2 solved elsewhere) = %d, want 1", got)
	}
	if got := c.NextPart(puzzle, "a", "99"); got != 2 {
		t.Fatalf("NextPart(another answer) = %d, want 2", got)
	}
}
