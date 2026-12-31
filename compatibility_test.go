package main

import (
	"strings"
	"testing"
)

func TestCompatibility(t *testing.T) {
	for _, tc := range []struct{ output, platform, expected string }{
		{"codex-cli " + testedCLI + "\r\n", "windows", "OK Codex"},
		{"codex-cli " + testedCLI, "linux", "untested"},
		{"codex-cli 0.180.0-alpha.5.10", "windows", "untested"},
		{"codex-cli 0.179.0", "windows", "untested"},
		{"", "windows", "unavailable"},
		{"unexpected private message", "windows", "unavailable"},
	} {
		got := compatibility(tc.output, tc.platform)
		if !strings.Contains(got, tc.expected) || !strings.Contains(got, testedCLI) || strings.Contains(got, "private") {
			t.Fatal(got)
		}
	}
}
