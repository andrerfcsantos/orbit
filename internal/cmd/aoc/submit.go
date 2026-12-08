package aoc

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/andrerfcsantos/orbit/internal/app"
	appaoc "github.com/andrerfcsantos/orbit/internal/app/aoc"
	"github.com/andrerfcsantos/orbit/internal/bootstrap"
	"github.com/andrerfcsantos/orbit/internal/cmd/internal/exit"
	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
	platformaoc "github.com/andrerfcsantos/orbit/internal/platform/aoc"
	platformconfig "github.com/andrerfcsantos/orbit/internal/platform/config"
	tuiaoc "github.com/andrerfcsantos/orbit/internal/transport/tui/aoc"
	"github.com/andrerfcsantos/orbit/internal/transport/tui/prompt"
	"github.com/spf13/cobra"
)

const cacheHelp = `What Advent of Code says of each answer is kept in a cache, by puzzle, part
and input, since each user has an input, and answers, of their own. An answer
the replies so far rule out is not sent: one given before, one no higher than
an answer that was too low or no lower than one that was too high, any but the
right answer once it is known, any to a part known solved elsewhere, and any
before the wait Advent of Code asks for is over. --force sends it anyway. With
no --part, part 1's right answer isn't sent to part 2, even with --force: give
--part 2. orb aoc cache shows what is known. Two accounts can be given the same
input: answering as more than one, give each its own --cache-dir.`

func newSubmit(provider app.RuntimeProvider, manager *platformconfig.Manager) *cobra.Command {
	var (
		part   int
		input  string
		force  bool
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "submit <answer>",
		Short: "Send an answer, and show what Advent of Code says of it",
		Long: `Send the answer to a part of a puzzle, and show what Advent of Code says of it:
right, too high, too low, or wrong, and how long to wait before the next one.
An answer of - is read from stdin. An answer starting with - follows --, as in
orb aoc submit -- -12.

--part is part 1 unless part 1 is known solved, then part 2, but for part 1's
right answer once both parts are known solved. --input names the
file of the puzzle's input the answer was worked out from; without it, the
input is downloaded again for each answer, so give it when you have it.

Without --day, the answer is to today's puzzle: just after midnight US Eastern,
that is the new one, so give --day to answer the day before.

An event's last day has no puzzle for part 2: once every other star is earned,
orb aoc submit --part 2 0 claims its star, as the site's button does.

` + cacheHelp + `

` + puzzleHelp + `

` + sessionHelp,
		Example: `  orb aoc submit 1458                   # today's puzzle
  orb aoc submit 1458 --day 2 --part 2 --input input.txt
  orb aoc submit --day 2 -- -12          # a negative answer
  go run . | orb aoc submit - --day 2`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return exit.Usage(errors.New("orb aoc submit takes the answer, and nothing else"))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime := provider()
			if runtime == nil {
				return errors.New("runtime is not initialized")
			}
			year, day, err := puzzleFlags(runtime)
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("part") {
				if err := core.ValidPart(part); err != nil {
					return exit.Usage(err)
				}
			}
			answer := args[0]
			if answer == "-" {
				if answer, err = readAnswer(cmd.InOrStdin()); err != nil {
					return exit.Usage(err)
				}
			}
			if asJSON && runtime.Config.GetBool(platformconfig.KeyLogStdout) {
				return exit.Usage(errors.New("logs go to stdout (log.stdout), so the log entry would " +
					"follow the JSON document there"))
			}
			var data []byte
			if input != "" {
				if data, err = os.ReadFile(input); err != nil {
					return exit.Usage(fmt.Errorf("reading --input: %w", withoutPath(err)))
				}
				if len(bytes.TrimSpace(data)) == 0 {
					return exit.Usage(errors.New("--input is empty"))
				}
			}
			if _, err := (appaoc.Service{}).Puzzle(year, day); err != nil {
				return failure(err)
			}
			session, err := sessionFor(runtime, "send the answer")
			if err != nil {
				return err
			}
			service, _, err := newService(runtime, session, nil)
			if err != nil {
				return err
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			sub, err := service.Submit(ctx, appaoc.Answer{
				Year: year, Day: day, Part: part, Answer: answer, Input: data, Force: force,
			})
			if err != nil {
				if errors.Is(err, platformaoc.ErrUnreadableCache) {
					return cacheFailure(err)
				}
				return failure(err)
			}

			out := cmd.OutOrStdout()
			if asJSON {
				err = tuiaoc.RenderSubmissionJSON(out, sub)
			} else {
				err = tuiaoc.RenderSubmission(out, sub, time.Now())
			}
			if err != nil {
				return exit.Fail(err)
			}
			if sub.Unsaved != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "The reply could not be kept in the answer cache: %v\n", sub.Unsaved)
			}
			if !sub.Done() {
				return exit.Fail(nil)
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&part, "part", "p", 0, "The part the answer is to, 1 or 2 (default: part 1, or part 2 once part 1 is known solved)")
	cmd.Flags().StringVarP(&input, "input", "i", "", "The puzzle's input file the answer is for; downloaded when not given")
	cmd.Flags().BoolVar(&force, "force", false, "Send the answer even when the cache rules it out (part 1's answer goes to part 2 only with --part 2)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print what came of the answer as JSON")
	manager.RegisterStringFlag(cmd, platformconfig.AOCCacheDirKey)
	return cmd
}

func newCache(provider app.RuntimeProvider, manager *platformconfig.Manager) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "cache",
		Short: "Show what Advent of Code said of the answers sent",
		Long: `Show what Advent of Code said of the answers sent: each part's right answer, or
what the wrong ones say it is above and below, and when the next answer is
taken. --day lists every answer to that day's puzzle; --year alone, or neither,
lists the parts of every puzzle answered that year, or ever.

` + cacheHelp,
		Example: `  orb aoc cache                # every part answered
  orb aoc cache --day 2         # each answer to day 2 of the latest event
  orb aoc cache clear --day 2`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return exit.Usage(errors.New("unknown command: orb aoc cache has clear"))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime := provider()
			if runtime == nil {
				return errors.New("runtime is not initialized")
			}
			filter, err := cacheFilter(runtime)
			if err != nil {
				return err
			}
			service, path, err := newService(runtime, "", nil)
			if err != nil {
				return err
			}
			entries, err := service.Cached(cmd.Context(), filter)
			if err != nil {
				return cacheFailure(err)
			}
			if asJSON {
				if runtime.Config.GetBool(platformconfig.KeyLogStdout) {
					return exit.Usage(errors.New("logs go to stdout (log.stdout), so the log entry would " +
						"follow the JSON document there"))
				}
				return tuiaoc.RenderCacheJSON(cmd.OutOrStdout(), entries)
			}
			return tuiaoc.RenderCache(cmd.OutOrStdout(), entries, filter.Day != 0, path, time.Now())
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print the cache as JSON")
	manager.RegisterPersistentStringFlag(cmd, platformconfig.AOCCacheDirKey)
	cmd.AddCommand(newCacheClear(provider))
	return cmd
}

func newCacheClear(provider app.RuntimeProvider) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "clear",
		Short: "Forget what Advent of Code said of the answers sent",
		Long: `Forget what Advent of Code said of the answers sent to the puzzles --day and
--year name, or to every puzzle with neither. With nothing to go by, the next
answers are sent whatever they are. It asks first, unless --yes.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return exit.Usage(errors.New("orb aoc cache clear takes no arguments: give the puzzle with --day and --year"))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime := provider()
			if runtime == nil {
				return errors.New("runtime is not initialized")
			}
			filter, err := cacheFilter(runtime)
			if err != nil {
				return err
			}
			service, _, err := newService(runtime, "", nil)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !yes {
				if !prompt.IsTerminal(cmd.InOrStdin()) || !prompt.IsTerminal(cmd.ErrOrStderr()) {
					return exit.Usage(errors.New("there is no terminal to ask at: add --yes to clear the cache without asking"))
				}
				question := "Forget every answer in the cache?"
				if entries, err := service.Cached(cmd.Context(), filter); err == nil {
					if len(entries) == 0 {
						fmt.Fprintln(out, "No answers are cached for that.")
						return nil
					}
					question = fmt.Sprintf("Forget the answers to %d %s?", len(entries), parts(len(entries)))
				} else if filter != (core.Filter{}) {
					return cacheFailure(err)
				} else if errors.Is(err, platformaoc.ErrNewerCache) {
					question = "A newer orb wrote the answer cache, which this one can't read. Remove it anyway?"
				} else {
					question = "The answer cache can't be read. Remove it?"
				}
				prompter := prompt.Prompter{Ctx: cmd.Context(), In: cmd.InOrStdin(), Out: cmd.ErrOrStderr()}
				ok, err := prompter.Confirm(question)
				if err != nil {
					return exit.Fail(err)
				}
				if !ok {
					fmt.Fprintln(out, "Nothing was changed.")
					return nil
				}
			}
			forgotten, err := service.Forget(cmd.Context(), filter)
			if err != nil {
				return cacheFailure(err)
			}
			switch {
			case forgotten.Newer:
				fmt.Fprintln(out, "Removed the answer cache, which a newer orb wrote.")
				return nil
			case forgotten.Unreadable:
				fmt.Fprintln(out, "Removed the answer cache, which couldn't be read.")
				return nil
			}
			fmt.Fprintf(out, "Forgot the answers to %d %s.\n", forgotten.Parts, parts(forgotten.Parts))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Clear without asking")
	return cmd
}

func parts(n int) string {
	if n == 1 {
		return "part"
	}
	return "parts"
}

// newService builds the service, and returns the path of the answer cache.
func newService(runtime *app.Runtime, session string, now func() time.Time) (appaoc.Service, string, error) {
	client := platformaoc.Client{BaseURL: baseURL, Session: session, UserAgent: userAgent(runtime)}
	dir, err := cacheDir(runtime.Config.GetString(platformconfig.KeyAOCCacheDir))
	if err != nil {
		return appaoc.Service{}, "", err
	}
	if dir == "" {
		name := runtime.Name
		if name == "" {
			name = bootstrap.AppName
		}
		dir = platformaoc.DefaultCacheDir(name)
	}
	path := filepath.Join(dir, platformaoc.AnswersFile)
	return appaoc.Service{
		Inputs:  client,
		Answers: client,
		Cache:   platformaoc.Store{Path: path},
		Now:     now,
	}, path, nil
}

// cacheDir reads aoc.cache-dir, which a shell may not have expanded: ~/ is
// the home directory, and any other relative path is refused, since it would
// be a cache of its own in every directory orb is run from.
func cacheDir(dir string) (string, error) {
	if rest, ok := strings.CutPrefix(dir, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", exit.Fail(fmt.Errorf("finding the home directory for %s: %w", platformconfig.KeyAOCCacheDir, err))
		}
		return filepath.Join(home, rest), nil
	}
	if dir != "" && !filepath.IsAbs(dir) {
		return "", exit.Usage(fmt.Errorf("%s is a relative path: give it whole, or starting with ~/", platformconfig.KeyAOCCacheDir))
	}
	return dir, nil
}

// puzzleFlags reads --year and --day.
func puzzleFlags(runtime *app.Runtime) (year, day int, err error) {
	if year, err = runtime.Config.Int(platformconfig.KeyAOCYear); err != nil {
		return 0, 0, exit.Usage(err)
	}
	if day, err = runtime.Config.Int(platformconfig.KeyAOCDay); err != nil {
		return 0, 0, exit.Usage(err)
	}
	return year, day, nil
}

// cacheFilter reads --year and --day as a filter: --day alone is a day of the
// latest event.
func cacheFilter(runtime *app.Runtime) (core.Filter, error) {
	year, day, err := puzzleFlags(runtime)
	if err != nil {
		return core.Filter{}, err
	}
	if day != 0 && year == 0 {
		year = core.CurrentYear(time.Now())
	}
	if year != 0 && year < core.FirstYear || day < 0 || year != 0 && day > core.Days(year) {
		return core.Filter{}, exit.Usage(errors.New("there is no such Advent of Code puzzle"))
	}
	return core.Filter{Year: year, Day: day}, nil
}

// sessionFor reads the session, which is needed to do what it says.
func sessionFor(runtime *app.Runtime, what string) (string, error) {
	session := platformaoc.CleanSession(runtime.Config.GetString(platformconfig.KeyAOCSession))
	if session == "" {
		return "", exit.Fail(fmt.Errorf("no Advent of Code session to %s with: "+
			"export ORBIT_AOC_SESSION or AOC_SESSION, or set aoc.session in your user config file, %s "+
			"(not in a repository's ./.orbit/config, where it could be committed)",
			what, runtime.Config.UserConfigFile()))
	}
	if !platformaoc.ValidSession(session) {
		return "", exit.Usage(errors.New("the Advent of Code session holds characters a cookie cannot: " +
			"copy the value of the session cookie alone"))
	}
	return session, nil
}

// readAnswer reads an answer from stdin: its one line.
func readAnswer(stdin io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(stdin, 4096))
	if err != nil {
		return "", fmt.Errorf("reading the answer from stdin: %w", err)
	}
	answer, err := core.CleanAnswer(string(data))
	if err != nil {
		return "", fmt.Errorf("reading the answer from stdin: %w", err)
	}
	return answer, nil
}

// cacheFailure explains a cache that can't be read.
func cacheFailure(err error) error {
	if errors.Is(err, platformaoc.ErrNewerCache) {
		return exit.Fail(fmt.Errorf("%w: update orb to use it", err))
	}
	if errors.Is(err, platformaoc.ErrUnreadableCache) {
		return exit.Fail(fmt.Errorf("%w: orb aoc cache clear, without --day or --year, starts it over", err))
	}
	return exit.Fail(err)
}
