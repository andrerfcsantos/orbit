package golang

import (
	"bytes"
	"strings"
	"testing"

	appgolang "github.com/andrerfcsantos/orbit/internal/app/golang"
	platformgolang "github.com/andrerfcsantos/orbit/internal/platform/golang"
	"github.com/andrerfcsantos/orbit/internal/transport/tui/prompt"
)

func TestRenderVersions(t *testing.T) {
	var out bytes.Buffer
	err := RenderVersions(&out, appgolang.Versions{
		Default: &platformgolang.Installation{Version: "go1.26.3", Root: "/usr/lib/go", Command: "/usr/bin/go", OnPath: true},
		Hidden:  &platformgolang.Installation{Version: "go1.27.4", Root: "/usr/local/go"},
		Standalone: []platformgolang.Installation{
			{Version: "go1.24.0", Root: "/home/me/sdk/go1.24.0"},
			{Version: "go1.25.1", Root: "/home/me/sdk/go1.25.1", Command: "/home/me/go/bin/go1.25.1"},
			{Version: "go1.26.1", Root: "/home/me/sdk/go1.26.1", Command: "/home/me/go/bin/go1.26.1", OnPath: true},
		},
	})
	want := `go        go1.26.3  /usr/lib/go            default
-         go1.27.4  /usr/local/go          not used: another Go comes first on your PATH
go1.24.0  go1.24.0  /home/me/sdk/go1.24.0  standalone, but its command is missing: orb go install go1.24.0 --standalone
go1.25.1  go1.25.1  /home/me/sdk/go1.25.1  standalone, but not on your PATH: /home/me/go/bin/go1.25.1
go1.26.1  go1.26.1  /home/me/sdk/go1.26.1  standalone
`
	if err != nil || out.String() != want {
		t.Errorf("%v, got:\n%s", err, out.String())
	}

	out.Reset()
	if err := RenderVersions(&out, appgolang.Versions{}); err != nil || !strings.Contains(out.String(), "not installed") {
		t.Errorf("%v, got:\n%s", err, out.String())
	}
}

func TestRenderResultSaysWhatIsLeftToDo(t *testing.T) {
	installed := platformgolang.Installation{Version: "go1.27.4", Root: "/usr/local/go"}
	for name, test := range map[string]struct {
		goos   string
		result appgolang.Result
		want   []string
		not    string
	}{
		"replaced": {"linux", appgolang.Result{Changed: true, Previous: "go1.26.3", OnPath: &installed},
			[]string{"Replaced go1.26.3 with go1.27.4"}, "PATH"},
		"already": {"linux", appgolang.Result{OnPath: &installed}, []string{"go1.27.4 is already installed"}, "PATH"},
		"first": {"linux", appgolang.Result{Changed: true},
			[]string{"Installed go1.27.4", "export PATH=", "bin"}, "still runs"},
		"first on Windows": {"windows", appgolang.Result{Changed: true}, []string{"Open a new terminal"}, "export"},
		"first on macOS":   {"darwin", appgolang.Result{Changed: true}, []string{"~/.zprofile"}, "~/.profile"},
		"shadowed": {"linux", appgolang.Result{Changed: true, Shadowed: true,
			OnPath: &platformgolang.Installation{Version: "go1.22", Command: "/usr/bin/go"}},
			[]string{"still runs go1.22, from /usr/bin/go"}, "export"},
	} {
		test.result.Version, test.result.Installed = "go1.27.4", installed
		var out bytes.Buffer
		if err := RenderResult(&out, test.goos, test.result); err != nil {
			t.Fatal(err)
		}
		for _, want := range test.want {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s: no %q in:\n%s", name, want, out.String())
			}
		}
		if strings.Contains(out.String(), test.not) {
			t.Errorf("%s: %q in:\n%s", name, test.not, out.String())
		}
	}
}

func TestReporterWritesALinePerStepWithoutATerminal(t *testing.T) {
	var out bytes.Buffer
	report := Reporter(&out)
	report(appgolang.Progress{Stage: appgolang.Downloading, Version: "go1.27.4", Total: 70_000_000})
	report(appgolang.Progress{Stage: appgolang.Downloading, Version: "go1.27.4", Done: 5, Total: 70_000_000})
	report(appgolang.Progress{Stage: appgolang.Installing, Version: "go1.27.4", Sudo: true})
	want := "Downloading go1.27.4 (70 MB)\nInstalling go1.27.4 as administrator, which may ask for your password\n"
	if out.String() != want {
		t.Errorf("got:\n%s", out.String())
	}
}

func TestReporterEndsTheLineOfADownloadThatFails(t *testing.T) {
	var out bytes.Buffer
	report := reporter(&out, true)
	report(appgolang.Progress{Stage: appgolang.Downloading, Version: "go1.27.4", Done: 7_000_000, Total: 70_000_000})
	report(appgolang.Progress{Stage: appgolang.Failed, Version: "go1.27.4"})
	if want := "\rDownloading go1.27.4   10% of 70 MB\n"; out.String() != want {
		t.Errorf("got %q", out.String())
	}
}

func TestChoose(t *testing.T) {
	for keys, want := range map[string]bool{"1": false, "2": true} {
		var out bytes.Buffer
		prompter := prompt.Prompter{In: strings.NewReader(keys), Out: &out}
		standalone, err := Choose(prompter, "go1.26.9", &platformgolang.Installation{Version: "go1.27.4"})
		if err != nil || standalone != want {
			t.Errorf("%s: %v, %v", keys, standalone, err)
		}
	}
}
