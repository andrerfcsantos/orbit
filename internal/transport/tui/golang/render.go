// Package golang renders `orb go` in a terminal.
package golang

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	appgolang "github.com/andrerfcsantos/orbit/internal/app/golang"
	platformgolang "github.com/andrerfcsantos/orbit/internal/platform/golang"
	"github.com/andrerfcsantos/orbit/internal/transport/tui/prompt"
	"github.com/andrerfcsantos/orbit/internal/transport/tui/styles"
)

// RenderVersions lists what is installed.
func RenderVersions(w io.Writer, versions appgolang.Versions) error {
	s := styles.For(w)
	if versions.Default == nil && len(versions.Standalone) == 0 {
		_, err := fmt.Fprintln(w, "Go is not installed: orb go install installs the latest.")
		return err
	}
	type row struct{ command, version, root, note string }
	var rows []row
	if d := versions.Default; d != nil {
		note := "default"
		if !d.OnPath {
			note = "default, but not on your PATH"
		}
		rows = append(rows, row{"go", d.Version, d.Root, note})
	}
	if h := versions.Hidden; h != nil {
		rows = append(rows, row{"-", h.Version, h.Root, "not used: another Go comes first on your PATH"})
	}
	for _, v := range versions.Standalone {
		note := "standalone"
		switch {
		case v.Command == "":
			note = "standalone, but its command is missing: orb go install " + v.Version + " --standalone"
		case !v.OnPath:
			note = "standalone, but not on your PATH: " + v.Command
		}
		rows = append(rows, row{v.Version, v.Version, v.Root, note})
	}
	var command, version, root int
	for _, r := range rows {
		command, version, root = max(command, len(r.command)), max(version, len(r.version)), max(root, len(r.root))
	}
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "%s  %s  %s  %s\n", s.Key.Render(fmt.Sprintf("%-*s", command, r.command)),
			s.Value.Render(fmt.Sprintf("%-*s", version, r.version)),
			s.Subtle.Render(fmt.Sprintf("%-*s", root, r.root)), r.note)
	}
	if versions.Default == nil {
		b.WriteString("There is no default Go: orb go install installs the latest as the default.\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// RenderJSON writes what is installed, as a script would read it.
func RenderJSON(w io.Writer, versions appgolang.Versions) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(versions)
}

// RenderResult says what an install did, and what is left for the user to do.
func RenderResult(w io.Writer, goos string, result appgolang.Result) error {
	s := styles.For(w)
	var b strings.Builder
	check := s.Success.Render("✓")
	switch {
	case !result.Changed:
		fmt.Fprintf(&b, "%s %s is already installed", check, result.Version)
	case result.Previous != "":
		fmt.Fprintf(&b, "%s Replaced %s with %s", check, result.Previous, result.Version)
	default:
		fmt.Fprintf(&b, "%s Installed %s", check, result.Version)
	}
	fmt.Fprintf(&b, " in %s\n", s.Subtle.Render(result.Installed.Root))

	if result.Standalone {
		if result.Installed.OnPath {
			fmt.Fprintf(&b, "  Run it as %s\n", s.Key.Render(result.Version))
		} else {
			bin := filepath.Dir(result.Installed.Command)
			fmt.Fprintf(&b, "  Run it as %s\n  %s %s is not on your PATH: add it to run %s by its name\n",
				s.Key.Render(result.Installed.Command), s.Warning.Render("!"), bin, result.Version)
		}
	} else {
		renderPath(&b, s, goos, result)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// renderPath says what the go command runs, when it is not what was installed.
func renderPath(b *strings.Builder, s styles.Styles, goos string, result appgolang.Result) {
	bin := filepath.Join(result.Installed.Root, "bin")
	switch {
	case result.Shadowed:
		fmt.Fprintf(b, "  %s The go command still runs %s, from %s: put %s before it on your PATH\n",
			s.Warning.Render("!"), result.OnPath.Version, result.OnPath.Command, bin)
	case result.OnPath == nil && goos == "windows":
		fmt.Fprintf(b, "  %s Open a new terminal to run go\n", s.Warning.Render("!"))
	case result.OnPath == nil:
		profile := "~/.profile"
		if goos == "darwin" {
			profile = "~/.zprofile"
		}
		fmt.Fprintf(b, "  %s There is no go command in this terminal. If a new one has none either, add this to %s:\n    %s\n",
			s.Warning.Render("!"), profile, s.Key.Render(`export PATH="$PATH:`+bin+`"`))
	}
}

// Reporter shows an install's progress: in a terminal, the download's on one line
// that is rewritten as it goes, and elsewhere a line for each step.
func Reporter(w io.Writer) func(appgolang.Progress) {
	return reporter(w, prompt.IsTerminal(w))
}

func reporter(w io.Writer, live bool) func(appgolang.Progress) {
	var last time.Time
	open := false
	return func(p appgolang.Progress) {
		if p.Stage != appgolang.Downloading && open {
			fmt.Fprintln(w)
			open = false
		}
		switch p.Stage {
		case appgolang.Failed:
			return
		case appgolang.Installing:
			how := ""
			if p.Sudo {
				how = " as administrator, which may ask for your password"
			}
			fmt.Fprintf(w, "Installing %s%s\n", p.Version, how)
			return
		}
		if !live {
			if p.Done == 0 {
				fmt.Fprintf(w, "Downloading %s (%s)\n", p.Version, megabytes(p.Total))
			}
			return
		}
		finished := p.Done >= p.Total
		if !finished && time.Since(last) < 100*time.Millisecond {
			return
		}
		last, open = time.Now(), true
		percent := int64(100)
		if p.Total > 0 {
			percent = min(100, p.Done*100/p.Total)
		}
		fmt.Fprintf(w, "\rDownloading %s  %3d%% of %s", p.Version, percent, megabytes(p.Total))
	}
}

func megabytes(bytes int64) string { return fmt.Sprintf("%.0f MB", float64(bytes)/1e6) }

// Choose asks how to install a version, and reports whether as a standalone one.
func Choose(prompter prompt.Prompter, version string, current *platformgolang.Installation) (standalone bool, err error) {
	asDefault := "run as go (--default)"
	if current != nil {
		asDefault = fmt.Sprintf("in place of %s (--default)", current.Version)
	}
	chosen, err := prompter.Select("Install "+version+" how?", []prompt.Option{
		{Label: "default", Detail: asDefault},
		{Label: "standalone", Detail: "run as " + version + " (--standalone)"},
	}, 0)
	return chosen == 1 && err == nil, err
}
