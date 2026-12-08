package aoc

import (
	"context"
	"errors"
	"fmt"

	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
	platformaoc "github.com/andrerfcsantos/orbit/internal/platform/aoc"
	"github.com/andrerfcsantos/orbit/internal/platform/logging"
	"go.uber.org/zap"
)

// Answer is an answer to send.
type Answer struct {
	// Year and Day name the puzzle, as Puzzle reads them.
	Year, Day int
	// Part is 1 or 2; 0 is part two once part one is known solved, or else
	// part one.
	Part   int
	Answer string
	// Input is the puzzle's input the answer was worked out from, which keys
	// the cache. It is downloaded when nil.
	Input []byte
	// Force sends the answer even when the cache rules it out.
	Force bool
}

// Submission is what came of an answer.
type Submission struct {
	Puzzle core.Puzzle `json:"puzzle"`
	Part   int         `json:"part"`
	Answer string      `json:"answer"`
	// Input identifies the input the answer is for.
	Input string `json:"input"`
	// Refusal says why the answer was not sent; nil when it was.
	Refusal *core.Refusal `json:"refusal,omitempty"`
	// Reply is what Advent of Code said; nil when the answer was not sent.
	Reply *core.Reply `json:"reply,omitempty"`
	// Entry is what is known of the part now.
	Entry core.Entry `json:"cache"`
	// Unsaved is why the reply could not be kept in the cache.
	Unsaved error `json:"-"`
}

// Done reports whether the part is solved with this answer, now or before.
func (s Submission) Done() bool {
	if s.Refusal != nil {
		return s.Refusal.Reason == core.AlreadyRight
	}
	return s.Reply != nil && s.Reply.Verdict == core.Right
}

// Submit sends an answer, unless what Advent of Code said of earlier answers,
// for the same input, already rules it out. A puzzle, part or answer that
// can't be is a *core.InvalidError.
func (s Service) Submit(ctx context.Context, a Answer) (Submission, error) {
	puzzle, err := s.Puzzle(a.Year, a.Day)
	if err != nil {
		return Submission{}, err
	}
	logging.AddFields(ctx,
		zap.Int("aoc.year", puzzle.Year),
		zap.Int("aoc.day", puzzle.Day),
		zap.Bool("aoc.today", a.Day == 0),
	)
	answer, err := core.CleanAnswer(a.Answer)
	if err != nil {
		return Submission{}, err
	}
	if a.Part != 0 {
		if err := core.ValidPart(a.Part); err != nil {
			return Submission{}, err
		}
	}
	if s.Answers == nil || s.Cache == nil {
		return Submission{}, errors.New("no client to send the answer with, or cache to keep it in")
	}

	input := a.Input
	if input == nil {
		logging.AddFields(ctx, zap.String("aoc.input.source", "download"))
		if s.Inputs == nil {
			return Submission{}, errors.New("no client to download the input with")
		}
		if input, err = s.Inputs.Input(ctx, puzzle.Year, puzzle.Day); err != nil {
			return Submission{}, explain(ctx, puzzle, s.now(), err, downloading)
		}
	} else {
		logging.AddFields(ctx, zap.String("aoc.input.source", "file"))
	}

	cache, err := s.Cache.Load()
	if err != nil {
		return Submission{}, err
	}
	sub := Submission{Puzzle: puzzle, Part: a.Part, Answer: answer, Input: core.InputID(input)}
	if sub.Part == 0 {
		sub.Part = cache.NextPart(puzzle, sub.Input, answer)
	}
	logging.AddFields(ctx, zap.Int("aoc.part", sub.Part), zap.Bool("aoc.force", a.Force))
	key := core.Key{Year: puzzle.Year, Day: puzzle.Day, Part: sub.Part, Input: sub.Input}
	sub.Entry = cache.Entry(key)
	logging.AddFields(ctx, zap.Int("aoc.cache.attempts", len(sub.Entry.Attempts)))

	if sub.Refusal = cache.Check(key, answer, s.now(), a.Part == 0, a.Force); sub.Refusal != nil {
		logging.AddFields(ctx, zap.String("aoc.refused", string(sub.Refusal.Reason)))
		logging.Summarize(ctx, fmt.Sprintf("did not send the answer to %s, part %d: %s",
			puzzle, sub.Part, sub.Refusal.Reason))
		return sub, nil
	}

	article, err := s.Answers.Answer(ctx, puzzle.Year, puzzle.Day, sub.Part, answer)
	if err != nil {
		return Submission{}, explain(ctx, puzzle, s.now(), err, answering)
	}
	reply := core.ReadReply(article)
	sub.Reply = &reply
	logging.AddFields(ctx, zap.String("aoc.verdict", string(reply.Verdict)))
	if reply.Wait > 0 {
		logging.AddFields(ctx, zap.Duration("aoc.wait", reply.Wait))
	}
	logging.Summarize(ctx, fmt.Sprintf("sent an answer to %s, part %d: %s", puzzle, sub.Part, reply.Verdict))

	// Read again: what changed while the answer was out is kept.
	fresh, err := s.Cache.Load()
	if err != nil {
		// What was read before the answer went out still says what the reply
		// means, though it can't be saved.
		sub.Unsaved = err
		sub.Entry = cache.Record(key, answer, reply, s.now())
		return sub, nil
	}
	cache = fresh
	sub.Entry = cache.Record(key, answer, reply, s.now())
	if err := s.Cache.Save(cache); err != nil {
		sub.Unsaved = err
	}
	return sub, nil
}

// Cached returns what is known of the answers to the puzzles the filter
// selects.
func (s Service) Cached(ctx context.Context, filter core.Filter) ([]core.Entry, error) {
	if s.Cache == nil {
		return nil, errors.New("no answer cache")
	}
	cache, err := s.Cache.Load()
	if err != nil {
		return nil, err
	}
	entries := cache.Select(filter)
	logging.AddFields(ctx, zap.Int("aoc.cache.entries", len(entries)))
	logging.Summarize(ctx, fmt.Sprintf("listed %d cached parts", len(entries)))
	return entries, nil
}

// Forgotten is what Forget removed.
type Forgotten struct {
	// Parts is how many parts were known of.
	Parts int
	// Unreadable is a cache removed whole, which could not be read, so how
	// many parts it held is not known.
	Unreadable bool
	// Newer is a cache removed whole that a newer orb wrote.
	Newer bool
}

// Forget removes what is known of the answers to the puzzles the filter
// selects. With no filter, the cache is removed whole, even if it can't be
// read.
func (s Service) Forget(ctx context.Context, filter core.Filter) (Forgotten, error) {
	if s.Cache == nil {
		return Forgotten{}, errors.New("no answer cache")
	}
	cache, err := s.Cache.Load()
	if filter == (core.Filter{}) {
		if err := s.Cache.Clear(); err != nil {
			return Forgotten{}, err
		}
		logging.AddFields(ctx, zap.Bool("aoc.cache.unreadable", err != nil))
		logging.Summarize(ctx, "cleared the answer cache")
		return Forgotten{Parts: len(cache.Entries), Unreadable: err != nil,
			Newer: errors.Is(err, platformaoc.ErrNewerCache)}, nil
	}
	if err != nil {
		return Forgotten{}, err
	}
	removed := cache.Remove(filter)
	if removed > 0 {
		if err := s.Cache.Save(cache); err != nil {
			return Forgotten{}, err
		}
	}
	logging.AddFields(ctx, zap.Int("aoc.cache.removed", removed))
	logging.Summarize(ctx, fmt.Sprintf("removed %d cached parts", removed))
	return Forgotten{Parts: removed}, nil
}
