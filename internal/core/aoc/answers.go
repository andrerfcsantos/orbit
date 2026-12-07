package aoc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
)

// MaxAnswerLength bounds an answer. The longest Advent of Code has asked for
// are some tens of characters.
const MaxAnswerLength = 200

// CleanAnswer returns an answer without the spaces around it, or an
// InvalidError saying why it can't be one.
func CleanAnswer(answer string) (string, error) {
	answer = strings.TrimSpace(answer)
	switch {
	case answer == "":
		return "", invalid("the answer is empty")
	case strings.ContainsAny(answer, "\r\n"):
		return "", invalid("the answer is more than one line")
	case len(answer) > MaxAnswerLength:
		return "", invalid("the answer is longer than %d characters", MaxAnswerLength)
	}
	return answer, nil
}

// ValidPart reports whether a part is one: 1 or 2.
func ValidPart(part int) error {
	if part != 1 && part != 2 {
		return invalid("a puzzle has parts 1 and 2")
	}
	return nil
}

// InputID identifies an input, which is different for each user, without
// holding it: a short hash of its contents. Line endings and the whitespace at
// its end don't count, so a copy saved by an editor is the same input.
func InputID(input []byte) string {
	normal := bytes.ReplaceAll(input, []byte("\r\n"), []byte("\n"))
	normal = bytes.TrimRight(normal, " \t\r\n")
	sum := sha256.Sum256(normal)
	return hex.EncodeToString(sum[:8])
}

// Key names the answers to one part of a puzzle, for one input: users have
// inputs of their own, with answers of their own.
type Key struct {
	Year  int    `json:"year"`
	Day   int    `json:"day"`
	Part  int    `json:"part"`
	Input string `json:"input"`
}

// Puzzle is the puzzle the key is a part of.
func (k Key) Puzzle() Puzzle { return Puzzle{Year: k.Year, Day: k.Day} }

// Attempt is an answer Advent of Code judged.
type Attempt struct {
	Answer  string    `json:"answer"`
	Verdict Verdict   `json:"verdict"`
	At      time.Time `json:"at"`
}

// Entry is what is known of one part of a puzzle, for one input.
type Entry struct {
	Key
	Attempts []Attempt `json:"attempts,omitempty"`
	// Solved is known when the part was solved, here or elsewhere.
	Solved bool `json:"solved,omitempty"`
	// Answer is the right answer, once one was given here.
	Answer string `json:"answer,omitempty"`
	// RetryAt is when Advent of Code takes another answer.
	RetryAt time.Time `json:"retry_at,omitzero"`
}

// Bounds are what the hints of wrong answers say of the right one: it is
// above Above and below Below. Either is nil when nothing says.
type Bounds struct {
	Above *big.Int
	Below *big.Int
}

// Known reports whether anything bounds the answer.
func (b Bounds) Known() bool { return b.Above != nil || b.Below != nil }

// Bounds gathers the hints of the entry's wrong answers.
func (e Entry) Bounds() Bounds {
	var b Bounds
	for _, attempt := range e.Attempts {
		n, ok := number(attempt.Answer)
		if !ok {
			continue
		}
		switch attempt.Verdict {
		case TooLow:
			if b.Above == nil || n.Cmp(b.Above) > 0 {
				b.Above = n
			}
		case TooHigh:
			if b.Below == nil || n.Cmp(b.Below) < 0 {
				b.Below = n
			}
		}
	}
	return b
}

// RefusalReason is why an answer was not sent.
type RefusalReason string

// The reasons an answer is not sent.
const (
	// AlreadyRight is the right answer, given before. Not a mistake: there is
	// nothing left to do.
	AlreadyRight RefusalReason = "already-right"
	// NotTheAnswer differs from the right answer, given before.
	NotTheAnswer RefusalReason = "not-the-answer"
	// Repeated was given before, and was wrong.
	Repeated RefusalReason = "repeated"
	// NotAbove is no higher than an answer that was too low.
	NotAbove RefusalReason = "not-above"
	// NotBelow is no lower than an answer that was too high.
	NotBelow RefusalReason = "not-below"
	// Wait is an answer given before Advent of Code takes another.
	Wait RefusalReason = "wait"
	// Solved is any answer to a part solved elsewhere, whose answer isn't
	// known: Advent of Code takes no more answers to it.
	Solved RefusalReason = "solved"
	// PartOneAnswer is part one's right answer, sent to part two only because
	// the part was not given.
	PartOneAnswer RefusalReason = "part-one-answer"
)

// Refusal says why an answer is not worth sending.
type Refusal struct {
	Reason RefusalReason `json:"reason"`
	// Because is the earlier attempt that rules the answer out, for every
	// reason but Wait.
	Because Attempt `json:"because,omitzero"`
	// RetryAt is when another answer is taken, for Wait.
	RetryAt time.Time `json:"retry_at,omitzero"`
}

// Check says why an answer is not worth sending, from what is known of the
// part: nil when nothing rules it out. Advent of Code judges an answer as the
// text it is, so 05 is not 5, while its hints compare numbers: only the bounds
// read answers as numbers.
func (e Entry) Check(answer string, now time.Time) *Refusal {
	if e.Answer != "" {
		if answer == e.Answer {
			return &Refusal{Reason: AlreadyRight, Because: e.right()}
		}
		return &Refusal{Reason: NotTheAnswer, Because: e.right()}
	}
	if e.Solved {
		return &Refusal{Reason: Solved}
	}
	for _, attempt := range e.Attempts {
		if attempt.Verdict.Judged() && attempt.Verdict != Right && answer == attempt.Answer {
			return &Refusal{Reason: Repeated, Because: attempt}
		}
	}
	if n, ok := number(answer); ok {
		b := e.Bounds()
		if b.Above != nil && n.Cmp(b.Above) <= 0 {
			return &Refusal{Reason: NotAbove, Because: e.bound(TooLow, b.Above)}
		}
		if b.Below != nil && n.Cmp(b.Below) >= 0 {
			return &Refusal{Reason: NotBelow, Because: e.bound(TooHigh, b.Below)}
		}
	}
	if now.Before(e.RetryAt) {
		return &Refusal{Reason: Wait, RetryAt: e.RetryAt}
	}
	return nil
}

// right is the attempt that was right.
func (e Entry) right() Attempt {
	right := Attempt{Answer: e.Answer, Verdict: Right}
	for _, attempt := range e.Attempts {
		if attempt.Verdict == Right {
			right = attempt
		}
	}
	return right
}

// bound finds the attempt that set a bound.
func (e Entry) bound(verdict Verdict, value *big.Int) Attempt {
	for _, attempt := range e.Attempts {
		if n, ok := number(attempt.Answer); ok && attempt.Verdict == verdict && n.Cmp(value) == 0 {
			return attempt
		}
	}
	return Attempt{Answer: value.String(), Verdict: verdict}
}

// Record keeps what Advent of Code replied to an answer.
func (e *Entry) Record(answer string, reply Reply, now time.Time) {
	if reply.Verdict.Judged() {
		e.Attempts = append(e.Attempts, Attempt{Answer: answer, Verdict: reply.Verdict, At: now})
	}
	switch reply.Verdict {
	case Right:
		e.Solved, e.Answer = true, answer
	case WrongLevel:
		// Part two is answered at the wrong level when it is solved, but also
		// while part one isn't: only part one's is sure to be solved.
		if e.Part == 1 {
			e.Solved = true
		}
	}
	switch {
	case reply.Wait > 0:
		e.RetryAt = now.Add(reply.Wait)
	case reply.Verdict.Judged():
		e.RetryAt = time.Time{}
	}
}

// Cache is what is known of every answer given.
type Cache struct {
	Entries []Entry `json:"entries"`
}

// Entry returns what is known of a part, for an input.
func (c Cache) Entry(key Key) Entry {
	for _, entry := range c.Entries {
		if entry.Key == key {
			return entry
		}
	}
	return Entry{Key: key}
}

// Put keeps an entry, replacing the one with its key.
func (c *Cache) Put(entry Entry) {
	for i := range c.Entries {
		if c.Entries[i].Key == entry.Key {
			c.Entries[i] = entry
			return
		}
	}
	c.Entries = append(c.Entries, entry)
}

// Check says why an answer to a part is not worth sending, as Entry.Check
// does. guessed is a part that was not given but taken from NextPart: part
// one's right answer, sent again, is then likelier part one's than part two's.
// force skips Entry.Check's reasons, but not that one, which a part given
// overrides.
func (c Cache) Check(key Key, answer string, now time.Time, guessed, force bool) *Refusal {
	entry := c.Entry(key)
	if guessed && key.Part == 2 && answer != entry.Answer {
		one := c.Entry(Key{Year: key.Year, Day: key.Day, Part: 1, Input: key.Input})
		if one.Answer != "" && answer == one.Answer {
			return &Refusal{Reason: PartOneAnswer, Because: one.right()}
		}
	}
	if force {
		return nil
	}
	return entry.Check(answer, now)
}

// Record keeps what Advent of Code replied to an answer to a part, and returns
// what is known of the part now. Part two answered right means part one is
// solved too, whether or not it was solved here; part two answered at the
// wrong level, once part one is solved, means part two is, but on the last
// day of an event.
func (c *Cache) Record(key Key, answer string, reply Reply, now time.Time) Entry {
	entry := c.Entry(key)
	entry.Record(answer, reply, now)
	c.Put(entry)
	if key.Part != 2 {
		return entry
	}
	one := c.Entry(Key{Year: key.Year, Day: key.Day, Part: 1, Input: key.Input})
	switch {
	case reply.Verdict == Right && !one.Solved:
		one.Solved = true
		c.Put(one)
	// Part two at the wrong level is solved, or locked: behind part one, or,
	// on an event's last day, behind every other star.
	case reply.Verdict == WrongLevel && one.Solved && key.Day != Days(key.Year):
		entry.Solved = true
		c.Put(entry)
	}
	return entry
}

// NextPart is the part an answer is to, when it was not given: part two once
// part one is known solved, unless both are and the answer is part one's
// (and not part two's).
func (c Cache) NextPart(puzzle Puzzle, input, answer string) int {
	one := c.Entry(Key{Year: puzzle.Year, Day: puzzle.Day, Part: 1, Input: input})
	if !one.Solved {
		return 1
	}
	two := c.Entry(Key{Year: puzzle.Year, Day: puzzle.Day, Part: 2, Input: input})
	if one.Answer != "" && two.Solved && answer == one.Answer && answer != two.Answer {
		return 1
	}
	return 2
}

// Filter selects entries by year and day; zero selects every one.
type Filter struct {
	Year int
	Day  int
}

func (f Filter) matches(key Key) bool {
	return (f.Year == 0 || key.Year == f.Year) && (f.Day == 0 || key.Day == f.Day)
}

// Select returns the entries the filter selects, by puzzle, part and input.
func (c Cache) Select(f Filter) []Entry {
	var selected []Entry
	for _, entry := range c.Entries {
		if f.matches(entry.Key) {
			selected = append(selected, entry)
		}
	}
	slices.SortFunc(selected, func(a, b Entry) int {
		switch {
		case a.Year != b.Year:
			return a.Year - b.Year
		case a.Day != b.Day:
			return a.Day - b.Day
		case a.Part != b.Part:
			return a.Part - b.Part
		}
		return strings.Compare(a.Input, b.Input)
	})
	return selected
}

// Remove forgets the entries the filter selects, and returns how many.
func (c *Cache) Remove(f Filter) int {
	before := len(c.Entries)
	c.Entries = slices.DeleteFunc(c.Entries, func(e Entry) bool { return f.matches(e.Key) })
	return before - len(c.Entries)
}

var integer = regexp.MustCompile(`^[+-]?[0-9]+$`)

// number reads an answer that is an integer, of any size.
func number(answer string) (*big.Int, bool) {
	if !integer.MatchString(answer) {
		return nil, false
	}
	return new(big.Int).SetString(strings.TrimPrefix(answer, "+"), 10)
}
