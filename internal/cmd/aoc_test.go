package cmd

import (
	"strings"
	"testing"

	"github.com/andrerfcsantos/orbit/internal/cmd/internal/exit"
)

func TestAOCInputRefusesAPuzzleThatDoesNotExist(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", "")
	t.Setenv("AOC_SESSION", "")
	_, stderr, code := run(t, "aoc", "input", "--year", "2024", "--day", "26")
	if code != exit.UsageCode || !strings.Contains(stderr, "days 1 to 25") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}

func TestAOCInputNeedsASession(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", "")
	t.Setenv("AOC_SESSION", "")
	_, stderr, code := run(t, "aoc", "input", "--year", "2020", "--day", "1")
	if code != exit.Failure || !strings.Contains(stderr, "ORBIT_AOC_SESSION") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}

func TestAOCSessionHasNoFlag(t *testing.T) {
	_, stderr, code := run(t, "aoc", "input", "--session", "abc")
	if code != exit.UsageCode || !strings.Contains(stderr, "unknown flag") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}

func TestConfigNamesTheAOCSessionFallback(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", "")
	t.Setenv("AOC_SESSION", "not-for-printing")
	stdout, _, code := run(t, "config", "aoc.session")
	if code != exit.Success {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stdout, "AOC_SESSION when nothing else sets it") || strings.Contains(stdout, "not-for-printing") {
		t.Fatalf("stdout:\n%s", stdout)
	}
}
