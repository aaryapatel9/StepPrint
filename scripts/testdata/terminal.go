// This test-only adapter replaces the interactive terminal with Codex app-server.
// It is compiled separately and never included in the release archive.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	if os.Getenv("CODEX_HOME") == "" || os.Getenv("STEPPRINT_HOME") == "" || !strings.Contains(strings.Join(os.Args, " "), "stepprint_local") {
		fmt.Fprintln(os.Stderr, "expected an isolated StepPrint demo")
		os.Exit(1)
	}
	repo, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	cmd := exec.Command(os.Getenv("FIXTURE_PYTHON"), "-B", os.Getenv("FIXTURE_SCRIPT"), os.Getenv("FIXTURE_CODEX"), repo, os.Getenv("STEPPRINT_TEST_BINARY"))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
