package aoc

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// SpanStyle is how Advent of Code shows a run of text.
type SpanStyle string

// The styles a page's prose uses.
const (
	Plain SpanStyle = ""
	// Emphasis is <em>: white, glowing, on the site.
	Emphasis SpanStyle = "emphasis"
	// Star is the gold of a star earned.
	Star SpanStyle = "star"
	// Code is <code>.
	Code SpanStyle = "code"
)

// Span is a run of text in one style. Link, when set, is where it leads.
type Span struct {
	Text  string    `json:"text"`
	Style SpanStyle `json:"style,omitempty"`
	Link  string    `json:"link,omitempty"`
}

// Paragraph is a block of prose.
type Paragraph []Span

// Text is the paragraph without its styles.
func (p Paragraph) Text() string {
	var b strings.Builder
	for _, span := range p {
		b.WriteString(span.Text)
	}
	return b.String()
}

// Article is the prose of a page's <main>: what Advent of Code said.
type Article []Paragraph

// Text is the article without its styles, a line per paragraph.
func (a Article) Text() string {
	lines := make([]string, 0, len(a))
	for _, p := range a {
		lines = append(lines, p.Text())
	}
	return strings.Join(lines, "\n")
}

// Verdict is what Advent of Code made of an answer.
type Verdict string

// The verdicts. Right, TooHigh, TooLow and Wrong judge the answer; the others
// say why it was not judged.
const (
	Right   Verdict = "right"
	TooHigh Verdict = "too-high"
	TooLow  Verdict = "too-low"
	// Wrong is a wrong answer with no hint of which way the right one lies.
	Wrong Verdict = "wrong"
	// TooSoon is an answer given before the wait after the last one was over.
	TooSoon Verdict = "too-soon"
	// WrongLevel is an answer to a part already solved, or not yet unlocked.
	WrongLevel Verdict = "wrong-level"
	// Unknown is a reply orb does not recognize.
	Unknown Verdict = "unknown"
)

// Judged reports whether the answer was judged right or wrong.
func (v Verdict) Judged() bool {
	return v == Right || v == TooHigh || v == TooLow || v == Wrong
}

// Reply is what Advent of Code answered to an answer.
type Reply struct {
	Verdict Verdict `json:"verdict"`
	// Wait is how long to wait before answering again; zero when the reply
	// does not say.
	Wait time.Duration `json:"-"`
	// Article is the reply as the site words it.
	Article Article `json:"article"`
}

var (
	// "Please wait one minute before trying again", "please wait 5 minutes".
	waitWords = regexp.MustCompile(`(?i)wait (an?|one|two|three|four|five|six|seven|eight|nine|ten|\d+) (second|minute|hour)s? before trying again`)
	// "You have 1m 2s left to wait".
	waitLeft = regexp.MustCompile(`(?i)you have ((?:\d+\s*[hms]\s*)+) left to wait`)
	waitPart = regexp.MustCompile(`(\d+)\s*([hms])`)
)

var numberWords = map[string]int{
	"a": 1, "an": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5,
	"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
}

// ReadReply makes out what an article in reply to an answer says.
func ReadReply(article Article) Reply {
	text := strings.Join(strings.Fields(article.Text()), " ")
	lower := strings.ReplaceAll(strings.ToLower(text), "’", "'")
	reply := Reply{Verdict: Unknown, Article: article}
	switch {
	// The last star of an event is met with congratulations instead.
	case strings.Contains(lower, "that's the right answer"),
		strings.Contains(lower, "you've finished every puzzle"):
		reply.Verdict = Right
	case strings.Contains(lower, "that's not the right answer"):
		reply.Verdict = Wrong
		if strings.Contains(lower, "your answer is too high") {
			reply.Verdict = TooHigh
		} else if strings.Contains(lower, "your answer is too low") {
			reply.Verdict = TooLow
		}
	case strings.Contains(lower, "you gave an answer too recently"):
		reply.Verdict = TooSoon
	case strings.Contains(lower, "you don't seem to be solving the right level"):
		reply.Verdict = WrongLevel
	}
	reply.Wait = readWait(text)
	return reply
}

func readWait(text string) time.Duration {
	if m := waitLeft.FindStringSubmatch(text); m != nil {
		var wait time.Duration
		for _, part := range waitPart.FindAllStringSubmatch(m[1], -1) {
			n, _ := strconv.Atoi(part[1])
			wait += time.Duration(n) * unit(part[2])
		}
		return wait
	}
	if m := waitWords.FindStringSubmatch(text); m != nil {
		n, ok := numberWords[strings.ToLower(m[1])]
		if !ok {
			n, _ = strconv.Atoi(m[1])
		}
		return time.Duration(n) * unit(m[2])
	}
	return 0
}

func unit(name string) time.Duration {
	switch strings.ToLower(name[:1]) {
	case "h":
		return time.Hour
	case "m":
		return time.Minute
	}
	return time.Second
}
