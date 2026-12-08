// Package aoc is `orb aoc`: Advent of Code.
package aoc

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/andrerfcsantos/orbit/internal/app"
	appaoc "github.com/andrerfcsantos/orbit/internal/app/aoc"
	"github.com/andrerfcsantos/orbit/internal/cmd/internal/exit"
	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
	platformaoc "github.com/andrerfcsantos/orbit/internal/platform/aoc"
	platformconfig "github.com/andrerfcsantos/orbit/internal/platform/config"
	"github.com/andrerfcsantos/orbit/internal/platform/logging"
	"github.com/andrerfcsantos/orbit/internal/transport/tui/styles"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

const puzzleHelp = `--day and --year name the puzzle. With neither, it is today's, while the event
runs, and so with --year alone when it is this event's. With --day alone, the
year is that of the latest event to have started: this year's in December, last
year's before then. Advent of Code has run since
2015: from December 1 to 25 until 2024, and to December 12 since 2025. Puzzles
unlock at midnight US Eastern time.`

const sessionHelp = `The input is your own, so orb downloads it, and sends answers, as you: with
the session cookie of your Advent of Code login. Copy it from your browser,
and export it as ORBIT_AOC_SESSION, or set aoc.session in your user config
file (not in a repository's ./.orbit/config, where it could be committed).
AOC_SESSION, which other Advent of Code tools read, is used when neither is
set.`

// baseURL is where inputs are downloaded from. Tests point it at a local server.
var baseURL = platformaoc.BaseURL

// New builds the `aoc` command group.
func New(provider app.RuntimeProvider, manager *platformconfig.Manager) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "aoc",
		Short: "Advent of Code: download puzzle inputs, send answers",
		Long: `Advent of Code, from the terminal: download a puzzle's input, send answers,
and see what Advent of Code said of them.

` + puzzleHelp + `

` + sessionHelp,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return exit.Usage(errors.New("unknown command: orb aoc has input, submit and cache"))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	manager.RegisterKeys(cmd, platformconfig.AOCSessionKey)
	manager.RegisterPersistentIntFlag(cmd, platformconfig.AOCDayKey)
	manager.RegisterPersistentIntFlag(cmd, platformconfig.AOCYearKey)
	cmd.AddCommand(newInput(provider), newSubmit(provider, manager), newCache(provider, manager))
	return cmd
}

func newInput(provider app.RuntimeProvider) *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "input",
		Short: "Download a puzzle's input",
		Long: `Download a puzzle's input, and print it, or save it with --output.

` + puzzleHelp + `

` + sessionHelp,
		Example: `  orb aoc input                     # today's, during the event
  orb aoc input --day 3 -o input.txt
  orb aoc input --day 7 --year 2019 > input.txt`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return exit.Usage(errors.New("orb aoc input takes no arguments: give the puzzle with --day and --year"))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			runtime := provider()
			if runtime == nil {
				return errors.New("runtime is not initialized")
			}
			year, err := runtime.Config.Int(platformconfig.KeyAOCYear)
			if err != nil {
				return exit.Usage(err)
			}
			day, err := runtime.Config.Int(platformconfig.KeyAOCDay)
			if err != nil {
				return exit.Usage(err)
			}
			session := platformaoc.CleanSession(runtime.Config.GetString(platformconfig.KeyAOCSession))

			// One clock reading, so the puzzle checked is the one downloaded, even
			// across midnight.
			now := time.Now()
			service := appaoc.Service{
				Inputs: platformaoc.Client{
					BaseURL:   baseURL,
					Session:   session,
					UserAgent: userAgent(runtime),
				},
				Now: func() time.Time { return now },
			}
			if _, err := service.Puzzle(year, day); err != nil {
				return failure(err)
			}
			toStdout := output == "" || output == "-"
			if toStdout && runtime.Config.GetBool(platformconfig.KeyLogStdout) {
				return exit.Usage(errors.New("logs go to stdout (log.stdout), so the log entry would " +
					"end up in the input: save it with --output instead"))
			}
			if session == "" {
				return exit.Fail(fmt.Errorf("no Advent of Code session to download the input with: "+
					"export ORBIT_AOC_SESSION or AOC_SESSION, or set aoc.session in your user config file, %s "+
					"(not in a repository's ./.orbit/config, where it could be committed)",
					runtime.Config.UserConfigFile()))
			}
			if !platformaoc.ValidSession(session) {
				return exit.Usage(errors.New("the Advent of Code session holds characters a cookie cannot: " +
					"copy the value of the session cookie alone"))
			}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			input, err := service.Input(ctx, year, day)
			if err != nil {
				return failure(err)
			}

			if toStdout {
				logging.AddFields(cmd.Context(), zap.String("aoc.output", "stdout"))
				_, err := cmd.OutOrStdout().Write(input.Data)
				return err
			}
			logging.AddFields(cmd.Context(), zap.String("aoc.output", "file"))
			if err := save(output, input.Data); err != nil {
				return exit.Fail(err)
			}
			out := cmd.OutOrStdout()
			s := styles.For(out)
			fmt.Fprintf(out, "%s the input of %s to %s\n",
				s.Success.Render("Saved"), input.Puzzle, s.Value.Render(output))
			return nil
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "",
		"Save the input to this file, creating its directory, rather than print it")
	return cmd
}

// failure gives an error its exit code: a puzzle that cannot be had is the
// caller's to fix.
func failure(err error) error {
	var invalid *core.InvalidError
	if errors.As(err, &invalid) {
		return exit.Usage(err)
	}
	return exit.Fail(err)
}

// save writes the input to path. Its errors name --output rather than the path,
// which is an argument, and so is not recorded on the canonical entry.
func save(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating the directory of --output: %w", withoutPath(err))
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("saving the input to --output: %w", withoutPath(err))
	}
	return nil
}

func withoutPath(err error) error {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

// userAgent names orb, as Advent of Code asks of automated tools.
func userAgent(runtime *app.Runtime) string {
	version := "dev"
	if runtime.BuildInfo != nil {
		version = runtime.BuildInfo.Version
	}
	return "orb/" + version + " (+https://github.com/andrerfcsantos/orbit)"
}
