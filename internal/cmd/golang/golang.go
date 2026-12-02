// Package golang is `orb go`: installing, updating and listing versions of Go.
package golang

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	goruntime "runtime"
	"strings"
	"syscall"

	"github.com/andrerfcsantos/orbit/internal/app"
	appgolang "github.com/andrerfcsantos/orbit/internal/app/golang"
	"github.com/andrerfcsantos/orbit/internal/cmd/internal/exit"
	core "github.com/andrerfcsantos/orbit/internal/core/golang"
	platformconfig "github.com/andrerfcsantos/orbit/internal/platform/config"
	platformgolang "github.com/andrerfcsantos/orbit/internal/platform/golang"
	tuigolang "github.com/andrerfcsantos/orbit/internal/transport/tui/golang"
	"github.com/andrerfcsantos/orbit/internal/transport/tui/prompt"
	"github.com/spf13/cobra"
)

const defaultHelp = `The default Go is the one the go command runs. On Linux, orb unpacks Go's archive
into /usr/local/go, using sudo when it needs to. The Go already there is replaced
only once the new one is downloaded, checked and unpacked. On macOS and Windows,
orb runs Go's own installer. On Linux and macOS, orb refuses to install over
anything that is not an install of Go. --root (go.root) names another directory: on Windows,
the one you chose in Go's installer.`

// baseURL is where releases are read from. Tests point it at a local server.
var baseURL = platformgolang.BaseURL

// New builds the `go` command group.
func New(provider app.RuntimeProvider, manager *platformconfig.Manager) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "go",
		Short: "Install, update and list versions of Go",
		Long: `Install Go, update it, and keep other versions of it beside the default one.

` + defaultHelp,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return exit.Usage(errors.New("unknown command: orb go has install, update and versions"))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	manager.RegisterPersistentStringFlag(cmd, platformconfig.GoRootKey)
	cmd.AddCommand(newInstall(provider), newUpdate(provider), newVersions(provider, manager))
	return cmd
}

// session is one command's service, stopped by Ctrl-C.
type session struct {
	service appgolang.Service
	machine platformgolang.Machine
	ctx     context.Context
	stop    context.CancelFunc
}

func open(cmd *cobra.Command, provider app.RuntimeProvider) (*session, error) {
	runtime := provider()
	if runtime == nil {
		return nil, errors.New("runtime is not initialized")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, exit.Fail(errors.New("there is no home directory to look for versions of Go in"))
	}
	version := "dev"
	if runtime.BuildInfo != nil {
		version = runtime.BuildInfo.Version
	}
	root := runtime.Config.GetString(platformconfig.KeyGoRoot)
	if rest, ok := strings.CutPrefix(root, "~/"); ok {
		// A config file's ~ is not expanded by any shell.
		root = home + string(os.PathSeparator) + rest
	}
	machine := platformgolang.Machine{
		GOOS: goruntime.GOOS,
		Root: root,
		Home: home,
		In:   cmd.InOrStdin(),
		Out:  cmd.ErrOrStderr(),
	}
	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	return &session{
		service: appgolang.Service{
			Releases: platformgolang.Client{BaseURL: baseURL, UserAgent: "orb/" + version},
			Machine:  machine,
			GOOS:     goruntime.GOOS,
			GOARCH:   goruntime.GOARCH,
			Progress: tuigolang.Reporter(cmd.ErrOrStderr()),
		},
		machine: machine,
		ctx:     ctx,
		stop:    stop,
	}, nil
}

func newInstall(provider app.RuntimeProvider) *cobra.Command {
	var flags installFlags
	cmd := &cobra.Command{
		Use:   "install [version]",
		Short: "Install the latest Go, or the version given",
		Long: `Install the latest Go as the default, or the version given.

The version is a release, such as 1.27.4 or 1.28rc1, or a line of them: 1.27 is the
newest 1.27 release. Up to Go 1.20, the first release of a line has its name, so
1.20 is that one.

Given a version, orb asks whether to install it as the default or standalone.
--default and --standalone answer without being asked (--no-standalone and
--no-default are the same two answers). Without a terminal, give one of them.

` + defaultHelp + `

A standalone version is a command of its own, such as go1.27.4, beside the
default. orb installs it as https://go.dev/doc/manage-install says to: the command
is built with go install, so a Go must be installed already, and it keeps its
version in the sdk directory of your home.`,
		Example: `  orb go install                       # the latest, as the default
  orb go install 1.26                  # asks: default or standalone?
  orb go install 1.26.1 --standalone   # run it as go1.26.1
  orb go install 1.28rc1 --default`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return exit.Usage(errors.New("orb go install takes one version"))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			standalone, answered, err := flags.standalone(cmd)
			if err != nil {
				return exit.Usage(err)
			}
			text := ""
			if len(args) == 1 {
				text = args[0]
			} else if !answered {
				// The latest is the default, unless a flag says otherwise.
				standalone, answered = false, true
			}
			interactive := prompt.IsTerminal(cmd.InOrStdin()) && prompt.IsTerminal(cmd.ErrOrStderr())
			if !answered && !interactive {
				return exit.Usage(errors.New("there is no terminal to ask at: add --default or --standalone"))
			}
			s, err := open(cmd, provider)
			if err != nil {
				return err
			}
			defer s.stop()
			release, err := s.service.Resolve(s.ctx, text)
			if err != nil {
				return failure(err)
			}
			if !answered {
				prompter := prompt.Prompter{Ctx: s.ctx, In: cmd.InOrStdin(), Out: cmd.ErrOrStderr()}
				if standalone, err = tuigolang.Choose(prompter, release.Version, s.machine.InRoot()); err != nil {
					return exit.Fail(err)
				}
			}
			install := s.service.InstallDefault
			if standalone {
				install = s.service.InstallStandalone
			}
			result, err := install(s.ctx, release)
			return report(cmd.OutOrStdout(), result, err)
		},
	}
	cmd.Flags().BoolVar(&flags.asDefault, "default", false, "Make it the version the go command runs, without asking")
	cmd.Flags().BoolVar(&flags.noStandalone, "no-standalone", false, "The same as --default")
	cmd.Flags().BoolVar(&flags.asStandalone, "standalone", false, "Install it as a command of its own, such as go1.27.4, without asking")
	cmd.Flags().BoolVar(&flags.noDefault, "no-default", false, "The same as --standalone")
	return cmd
}

// installFlags are the four ways to say how to install a version.
type installFlags struct{ asDefault, noStandalone, asStandalone, noDefault bool }

// standalone reports which of the two ways the flags given say, if any is.
func (f installFlags) standalone(cmd *cobra.Command) (standalone, answered bool, err error) {
	for _, flag := range []struct {
		name  string
		means bool
	}{
		{"default", !f.asDefault},
		{"no-standalone", !f.noStandalone},
		{"standalone", f.asStandalone},
		{"no-default", f.noDefault},
	} {
		if !cmd.Flags().Changed(flag.name) {
			continue
		}
		if answered && flag.means != standalone {
			return false, false, errors.New("the flags ask for both the default and a standalone version: give one or the other")
		}
		standalone, answered = flag.means, true
	}
	return standalone, answered, nil
}

func newUpdate(provider app.RuntimeProvider) *cobra.Command {
	return &cobra.Command{
		Use:   "update",
		Short: "Update the default Go to the latest version",
		Long: `Update the default Go to the latest stable version. Standalone versions stay as
they are: each is the version it is named after.

` + defaultHelp,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := open(cmd, provider)
			if err != nil {
				return err
			}
			defer s.stop()
			result, err := s.service.Update(s.ctx)
			return report(cmd.OutOrStdout(), result, err)
		},
	}
}

func newVersions(provider app.RuntimeProvider, manager *platformconfig.Manager) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "versions",
		Short: "List the versions of Go installed: the default one, and the standalone ones",
		Long: `List the versions of Go installed: the default one, which the go command runs,
and the standalone ones, each with a command of its own, such as go1.27.4.

Versions the go command downloads by itself, to suit a go.mod, are not listed.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := open(cmd, provider)
			if err != nil {
				return err
			}
			defer s.stop()
			versions, err := s.service.Versions(s.ctx)
			if err != nil {
				return exit.Fail(err)
			}
			if provider().Config.GetBool(platformconfig.KeyGoJSON) {
				return tuigolang.RenderJSON(cmd.OutOrStdout(), versions)
			}
			return tuigolang.RenderVersions(cmd.OutOrStdout(), versions)
		},
	}
	manager.RegisterBoolFlag(cmd, platformconfig.GoJSONKey)
	return cmd
}

func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return exit.Usage(fmt.Errorf("%s takes no arguments", cmd.CommandPath()))
	}
	return nil
}

// report says what an install did.
func report(w io.Writer, result appgolang.Result, err error) error {
	if err != nil {
		return failure(err)
	}
	return tuigolang.RenderResult(w, goruntime.GOOS, result)
}

// failure gives an error its exit code: a version there is no release of is the
// caller's to fix.
func failure(err error) error {
	var invalid *core.InvalidError
	if errors.As(err, &invalid) {
		return exit.Usage(err)
	}
	return exit.Fail(err)
}
