package aoc

import (
	"errors"
	"io"
	"net/url"
	"slices"
	"strings"

	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// ErrNoArticle is a page with no prose in its <main>: not one of Advent of
// Code's replies.
var ErrNoArticle = errors.New("the page Advent of Code answered with has nothing to read in it")

// ReadArticle reads the prose of a page's <main>, a paragraph per block, with
// the styles the site gives it. Links are made absolute against base, the
// page's address.
func ReadArticle(page io.Reader, base string) (core.Article, error) {
	baseURL, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(page)
	if err != nil {
		return nil, err
	}
	main := find(doc, func(n *html.Node) bool { return n.DataAtom == atom.Main })
	if main == nil {
		return nil, ErrNoArticle
	}
	r := &reader{base: baseURL}
	r.walk(main, core.Plain, "")
	r.flush()
	if len(r.article) == 0 {
		return nil, ErrNoArticle
	}
	return r.article, nil
}

type reader struct {
	base      *url.URL
	article   core.Article
	paragraph core.Paragraph
}

// blocks start a paragraph of their own.
var blocks = []atom.Atom{atom.P, atom.Article, atom.Div, atom.H1, atom.H2, atom.H3, atom.Li, atom.Pre, atom.Ul, atom.Ol}

func (r *reader) walk(n *html.Node, style core.SpanStyle, link string) {
	switch n.Type {
	case html.TextNode:
		r.text(n.Data, style, link)
		return
	case html.ElementNode:
	default:
		return
	}
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Noscript:
		return
	case atom.Br:
		r.flush()
		return
	case atom.Em:
		style = core.Emphasis
		if hasClass(n, "star") {
			style = core.Star
		}
	case atom.Code:
		style = core.Code
	case atom.A:
		if href, err := url.Parse(attr(n, "href")); err == nil && attr(n, "href") != "" {
			if abs := r.base.ResolveReference(href); abs.Scheme == "http" || abs.Scheme == "https" {
				link = abs.String()
			}
		}
	case atom.Span:
		switch {
		// The links to share a victory on, which the site shows on hover.
		case hasClass(n, "share-content"):
			return
		case hasClass(n, "day-success"):
			style = core.Star
		}
	}
	block := slices.Contains(blocks, n.DataAtom)
	if block {
		r.flush()
	}
	if n.DataAtom == atom.Li {
		r.text("• ", core.Plain, "")
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		r.walk(child, style, link)
	}
	if block {
		r.flush()
	}
}

// text adds text to the paragraph, its whitespace collapsed as a browser does.
func (r *reader) text(text string, style core.SpanStyle, link string) {
	words := strings.Fields(text)
	var b strings.Builder
	if startsSpace(text) && !r.endsInSpace() {
		b.WriteByte(' ')
	}
	b.WriteString(strings.Join(words, " "))
	if endsSpace(text) && len(words) > 0 {
		b.WriteByte(' ')
	}
	collapsed := b.String()
	if collapsed == "" {
		return
	}
	if last := len(r.paragraph) - 1; last >= 0 && r.paragraph[last].Style == style && r.paragraph[last].Link == link {
		r.paragraph[last].Text += collapsed
		return
	}
	r.paragraph = append(r.paragraph, core.Span{Text: collapsed, Style: style, Link: link})
}

// endsInSpace reports whether a space would be the paragraph's first, or
// follow another.
func (r *reader) endsInSpace() bool {
	last := len(r.paragraph) - 1
	return last < 0 || strings.HasSuffix(r.paragraph[last].Text, " ")
}

// flush ends the paragraph, without the space it may end in.
func (r *reader) flush() {
	if last := len(r.paragraph) - 1; last >= 0 {
		r.paragraph[last].Text = strings.TrimRight(r.paragraph[last].Text, " ")
		if r.paragraph[last].Text == "" {
			r.paragraph = r.paragraph[:last]
		}
	}
	if len(r.paragraph) > 0 {
		r.article = append(r.article, r.paragraph)
	}
	r.paragraph = nil
}

func startsSpace(s string) bool { return s != "" && strings.TrimLeft(s, " \t\r\n\f") != s }
func endsSpace(s string) bool   { return s != "" && strings.TrimRight(s, " \t\r\n\f") != s }

func find(n *html.Node, match func(*html.Node) bool) *html.Node {
	if match(n) {
		return n
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if found := find(child, match); found != nil {
			return found
		}
	}
	return nil
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}
