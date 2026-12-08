// Package aoc renders `orb aoc` in a terminal, in Advent of Code's colours.
package aoc

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	appaoc "github.com/andrerfcsantos/orbit/internal/app/aoc"
	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
	"github.com/andrerfcsantos/orbit/internal/transport/tui/styles"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"
)

// Advent of Code's colours.
var (
	siteGreen  = lipgloss.Color("#00cc00") // the title
	linkGreen  = lipgloss.Color("#009900") // links
	starGold   = lipgloss.Color("#ffff66") // stars
	wrongRed   = lipgloss.Color("#ff4672")
	quietGrey  = lipgloss.Color("#888888")
	maxColumns = 80
)

// palette is how each part of the output looks on the writer.
type palette struct {
	title, link, star, emphasis, code, wrong, quiet, label lipgloss.Style
	links                                                  bool
}

func paletteFor(w io.Writer) palette {
	s := styles.For(w)
	plain := lipgloss.NewStyle()
	if s.Profile == colorprofile.NoTTY {
		return palette{plain, plain, plain, plain, plain, plain, plain, plain, false}
	}
	return palette{
		title:    lipgloss.NewStyle().Bold(true).Foreground(s.Color(siteGreen)),
		link:     lipgloss.NewStyle().Foreground(s.Color(linkGreen)),
		star:     lipgloss.NewStyle().Bold(true).Foreground(s.Color(starGold)),
		emphasis: lipgloss.NewStyle().Bold(true),
		code:     lipgloss.NewStyle().Bold(true),
		wrong:    lipgloss.NewStyle().Bold(true).Foreground(s.Color(wrongRed)),
		quiet:    lipgloss.NewStyle().Foreground(s.Color(quietGrey)),
		label:    lipgloss.NewStyle().Foreground(s.Color(siteGreen)),
		links:    s.Profile > colorprofile.ASCII,
	}
}

// width is how wide to wrap prose: the terminal's, up to maxColumns.
func width(w io.Writer) int {
	if file, ok := w.(*os.File); ok {
		if columns, _, err := term.GetSize(file.Fd()); err == nil && columns > 0 {
			return min(columns, maxColumns)
		}
	}
	return maxColumns
}

// RenderSubmission shows what came of an answer: what Advent of Code said, as
// the site shows it, then what that means for the next answer.
func RenderSubmission(w io.Writer, sub appaoc.Submission, now time.Time) error {
	p := paletteFor(w)
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n\n", p.title.Render("Advent of Code"),
		p.quiet.Render(fmt.Sprintf("%d · day %d · part %d · %s", sub.Puzzle.Year, sub.Puzzle.Day, sub.Part, printable(sub.Answer))))
	if sub.Reply != nil {
		b.WriteString(article(p, sub.Reply.Article, width(w)))
		b.WriteString("\n")
		verdict(&b, p, sub)
	} else {
		refusal(&b, p, sub)
	}
	if !sub.Done() {
		if bounds := sub.Entry.Bounds(); bounds.Known() {
			fmt.Fprintf(&b, "  The answer is %s.\n", boundsText(p, bounds))
		}
		if sub.Entry.RetryAt.After(now) {
			fmt.Fprintf(&b, "  Advent of Code takes another answer at %s, in %s.\n",
				p.emphasis.Render(clock(sub.Entry.RetryAt, now)), wait(sub.Entry.RetryAt.Sub(now)))
		}
	}
	// A part solved takes no answer, forced or not; part 1's answer goes to
	// part 2 with --part 2.
	if r := sub.Refusal; r != nil && !slices.Contains([]core.RefusalReason{
		core.AlreadyRight, core.NotTheAnswer, core.Solved, core.PartOneAnswer}, r.Reason) {
		fmt.Fprintf(&b, "  %s\n", p.quiet.Render("--force sends it anyway."))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func verdict(b *strings.Builder, p palette, sub appaoc.Submission) {
	answer := printable(sub.Answer)
	switch sub.Reply.Verdict {
	case core.Right:
		fmt.Fprintf(b, "%s %s is the right answer to part %d.\n", p.star.Render("★"), p.star.Render(answer), sub.Part)
	case core.TooHigh:
		fmt.Fprintf(b, "%s %s is too high.\n", p.wrong.Render("✗"), answer)
	case core.TooLow:
		fmt.Fprintf(b, "%s %s is too low.\n", p.wrong.Render("✗"), answer)
	case core.Wrong:
		fmt.Fprintf(b, "%s %s is not the right answer.\n", p.wrong.Render("✗"), answer)
	case core.TooSoon:
		fmt.Fprintf(b, "%s Not judged: the last answer was too recent.\n", p.wrong.Render("✗"))
	case core.WrongLevel:
		if sub.Part == 1 {
			fmt.Fprintf(b, "%s Not judged: part 1 is solved already. Send part 2's answer with --part 2.\n", p.wrong.Render("✗"))
		} else {
			if sub.Entry.Solved {
				fmt.Fprintf(b, "%s Not judged: part 2 is solved already.\n", p.wrong.Render("✗"))
			} else if sub.Puzzle.Day == core.Days(sub.Puzzle.Year) {
				fmt.Fprintf(b, "%s Not judged: part 2 is solved already, or isn't open yet: on an event's last day, "+
					"it opens once part 1 and every other star are.\n", p.wrong.Render("✗"))
			} else {
				fmt.Fprintf(b, "%s Not judged: part 2 is solved already, or part 1 isn't yet.\n", p.wrong.Render("✗"))
			}
		}
	default:
		fmt.Fprintf(b, "%s orb can't tell what Advent of Code made of the answer: read its reply above.\n", p.wrong.Render("?"))
	}
}

func refusal(b *strings.Builder, p palette, sub appaoc.Submission) {
	r := sub.Refusal
	answer := printable(sub.Answer)
	because := printable(r.Because.Answer)
	when := ""
	if !r.Because.At.IsZero() {
		when = ", sent " + date(r.Because.At)
	}
	switch r.Reason {
	case core.AlreadyRight:
		fmt.Fprintf(b, "%s %s is the right answer to part %d%s. There is nothing left to send.\n",
			p.star.Render("★"), p.star.Render(because), sub.Part, when)
		return
	case core.NotTheAnswer:
		fmt.Fprintf(b, "%s Not sent: the right answer to part %d is %s%s.\n",
			p.wrong.Render("✗"), sub.Part, p.star.Render(because), when)
	case core.Repeated:
		fmt.Fprintf(b, "%s Not sent: %s was sent before%s, and was %s.\n",
			p.wrong.Render("✗"), answer, when, verdictText(r.Because.Verdict))
	case core.NotAbove:
		fmt.Fprintf(b, "%s Not sent: %s can't be right, since %s was too low%s.\n",
			p.wrong.Render("✗"), answer, because, when)
	case core.NotBelow:
		fmt.Fprintf(b, "%s Not sent: %s can't be right, since %s was too high%s.\n",
			p.wrong.Render("✗"), answer, because, when)
	case core.Wait:
		fmt.Fprintf(b, "%s Not sent: the last answer was too recent.\n", p.wrong.Render("✗"))
	case core.Solved:
		fmt.Fprintf(b, "%s Not sent: part %d is solved already, so Advent of Code takes no more answers to it.\n",
			p.wrong.Render("✗"), sub.Part)
	case core.PartOneAnswer:
		fmt.Fprintf(b, "%s Not sent: %s is the right answer to part 1%s. If it is part 2's too, give --part 2.\n",
			p.wrong.Render("✗"), p.star.Render(because), when)
		if sub.Puzzle.Day == core.Days(sub.Puzzle.Year) {
			fmt.Fprintf(b, "  On an event's last day, part 2 has no puzzle: once every other star is earned, "+
				"orb aoc submit --part 2 0 claims it.\n")
		}
	}
}

// article lays out what the site said, wrapped to width, in its colours.
func article(p palette, a core.Article, columns int) string {
	var b strings.Builder
	for i, paragraph := range a {
		if i > 0 {
			b.WriteString("\n")
		}
		var line strings.Builder
		for _, span := range paragraph {
			line.WriteString(spanStyle(p, span).Render(printable(span.Text)))
		}
		b.WriteString(lipgloss.Wrap(line.String(), columns, ""))
		b.WriteString("\n")
	}
	return b.String()
}

func spanStyle(p palette, span core.Span) lipgloss.Style {
	var style lipgloss.Style
	switch span.Style {
	case core.Star:
		style = p.star
	case core.Emphasis:
		style = p.emphasis
	case core.Code:
		style = p.code
	}
	if span.Link != "" {
		style = p.link
		// A link holding a control character could end the terminal's sequence
		// early; it is shown as text alone.
		if p.links && printable(span.Link) == span.Link {
			style = style.Hyperlink(span.Link)
		}
	}
	return style
}

// RenderCache lists what is known of the answers given. With detail, every
// answer is listed under its part.
func RenderCache(w io.Writer, entries []core.Entry, detail bool, path string, now time.Time) error {
	p := paletteFor(w)
	var b strings.Builder
	if len(entries) == 0 {
		b.WriteString("No answers are cached: orb aoc submit keeps what Advent of Code says of each one.\n")
	}
	if detail {
		for i, entry := range entries {
			if i > 0 {
				b.WriteString("\n")
			}
			cacheDetail(&b, p, entry, now)
		}
	} else {
		cacheTable(&b, p, entries, now)
	}
	if path != "" {
		fmt.Fprintf(&b, "\n%s\n", p.quiet.Render("Kept in "+path))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func cacheTable(b *strings.Builder, p palette, entries []core.Entry, now time.Time) {
	type row struct{ puzzle, status, attempts, input string }
	rows := make([]row, 0, len(entries))
	for _, e := range entries {
		attempts := fmt.Sprintf("%d answers", len(e.Attempts))
		if len(e.Attempts) == 1 {
			attempts = "1 answer"
		}
		rows = append(rows, row{
			puzzle:   fmt.Sprintf("%d day %-2d part %d", e.Year, e.Day, e.Part),
			status:   status(p, e, now),
			attempts: attempts,
			input:    "input " + e.Input,
		})
	}
	var puzzle, status, attempts int
	for _, r := range rows {
		puzzle = max(puzzle, lipgloss.Width(r.puzzle))
		status = max(status, lipgloss.Width(r.status))
		attempts = max(attempts, lipgloss.Width(r.attempts))
	}
	for _, r := range rows {
		fmt.Fprintf(b, "%s  %s  %s  %s\n", p.label.Render(pad(r.puzzle, puzzle)), pad(r.status, status),
			pad(r.attempts, attempts), p.quiet.Render(r.input))
	}
}

func cacheDetail(b *strings.Builder, p palette, e core.Entry, now time.Time) {
	fmt.Fprintf(b, "%s %s\n", p.label.Render(fmt.Sprintf("%d · day %d · part %d", e.Year, e.Day, e.Part)),
		p.quiet.Render("· input "+e.Input))
	fmt.Fprintf(b, "  %s\n", status(p, e, now))
	var widest int
	for _, a := range e.Attempts {
		widest = max(widest, lipgloss.Width(printable(a.Answer)))
	}
	for _, a := range e.Attempts {
		text := verdictText(a.Verdict)
		switch a.Verdict {
		case core.Right:
			text = p.star.Render(text)
		default:
			text = p.wrong.Render(text)
		}
		fmt.Fprintf(b, "  %s  %s  %s\n", p.quiet.Render(a.At.Local().Format("Jan _2 15:04:05")),
			pad(printable(a.Answer), widest), text)
	}
}

// status is what is known of a part, in a few words.
func status(p palette, e core.Entry, now time.Time) string {
	var s string
	switch bounds := e.Bounds(); {
	case e.Answer != "":
		s = p.star.Render("★ " + printable(e.Answer))
	case e.Solved:
		s = p.star.Render("★") + " solved elsewhere"
	case bounds.Known():
		s = boundsText(p, bounds)
	default:
		s = "unsolved"
	}
	if !e.Solved && e.RetryAt.After(now) {
		s += p.quiet.Render(" · next answer at " + clock(e.RetryAt, now))
	}
	return s
}

func boundsText(p palette, b core.Bounds) string {
	var parts []string
	if b.Above != nil {
		parts = append(parts, "above "+p.emphasis.Render(b.Above.String()))
	}
	if b.Below != nil {
		parts = append(parts, "below "+p.emphasis.Render(b.Below.String()))
	}
	return strings.Join(parts, " and ")
}

func verdictText(v core.Verdict) string {
	switch v {
	case core.Right:
		return "right"
	case core.TooHigh:
		return "too high"
	case core.TooLow:
		return "too low"
	}
	return "wrong"
}

// clock is a time of day, with its date when it isn't today.
func clock(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04:05")
	}
	return t.Format("Jan 2 15:04:05")
}

func date(t time.Time) string { return t.Local().Format("Jan 2 at 15:04") }

// wait is a duration as Advent of Code words one: 1m 2s.
func wait(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Second {
		d = time.Second
	}
	var parts []string
	if h := d / time.Hour; h > 0 {
		parts = append(parts, fmt.Sprintf("%dh", h))
	}
	if m := d % time.Hour / time.Minute; m > 0 {
		parts = append(parts, fmt.Sprintf("%dm", m))
	}
	if s := d % time.Minute / time.Second; s > 0 {
		parts = append(parts, fmt.Sprintf("%ds", s))
	}
	return strings.Join(parts, " ")
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-lipgloss.Width(s)))
}

// printable drops the control characters text from elsewhere could hold,
// which a terminal would act on.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// entryJSON is an entry with the bounds its hints set.
type entryJSON struct {
	core.Entry
	Above string `json:"above,omitempty"`
	Below string `json:"below,omitempty"`
}

func withBounds(e core.Entry) entryJSON {
	j := entryJSON{Entry: e}
	b := e.Bounds()
	if b.Above != nil {
		j.Above = b.Above.String()
	}
	if b.Below != nil {
		j.Below = b.Below.String()
	}
	return j
}

// RenderSubmissionJSON writes what came of an answer, as a script would read
// it.
func RenderSubmissionJSON(w io.Writer, sub appaoc.Submission) error {
	type submissionJSON struct {
		appaoc.Submission
		Sent  bool      `json:"sent"`
		Right bool      `json:"right"`
		Entry entryJSON `json:"cache"`
	}
	return encode(w, submissionJSON{Submission: sub, Sent: sub.Reply != nil, Right: sub.Done(), Entry: withBounds(sub.Entry)})
}

// RenderCacheJSON writes the cache's entries, as a script would read them.
func RenderCacheJSON(w io.Writer, entries []core.Entry) error {
	out := make([]entryJSON, 0, len(entries))
	for _, e := range entries {
		out = append(out, withBounds(e))
	}
	return encode(w, out)
}

func encode(w io.Writer, v any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(v)
}
