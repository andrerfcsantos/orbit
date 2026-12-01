package cmd

import (
	"strings"
	"testing"

	"github.com/andrerfcsantos/orbit/internal/cmd/internal/exit"
)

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
