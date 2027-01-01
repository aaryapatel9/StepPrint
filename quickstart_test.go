package main

import (
	"errors"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDemoProvider(t *testing.T) {
	provider := &demoProvider{}
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader("private-prompt"))
		out := httptest.NewRecorder()
		provider.ServeHTTP(out, req)
		body := out.Body.String()
		if strings.Contains(body, "private-prompt") || strings.Contains(body, "exec_command") != (i == 0) || !strings.Contains(body, "response.completed") {
			t.Fatal(body)
		}
	}
}

func TestDemoIsolation(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "private")
	t.Setenv("CODEX_HOME", "personal")
	t.Setenv("STEPPRINT_HOME", "history")
	env := strings.Join(demoEnv("fixture", "store"), "\n")
	if strings.Contains(env, "OPENAI_API_KEY=") || strings.Contains(env, "CODEX_HOME=personal") || !strings.Contains(env, "STEPPRINT_HOME=store") {
		t.Fatal("profile isolation failed")
	}
}

func TestDemoCancel(t *testing.T) {
	exe := os.Getenv("STEPPRINT_TEST_BINARY")
	if exe == "" {
		t.Skip("requires separate StepPrint executable")
	}
	var dir string
	stop := errors.New("cancelled")
	err := quickstart(exe, "unused", func(_, repo, _ string, _ []string) error {
		dir = repo
		return stop
	})
	if !errors.Is(err, stop) || dir == "" {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(dir)); !os.IsNotExist(err) {
		t.Fatal("temporary data remains")
	}
}

// Only the test adapter approves the known generated hooks. Interactive
// users always review them in Codex.
func TestQuickstartCodex(t *testing.T) {
	exe := os.Getenv("STEPPRINT_TEST_BINARY")
	if exe == "" {
		t.Skip("requires separate StepPrint executable and Codex")
	}
	cli, err := codexCLI()
	if err != nil {
		t.Fatal(err)
	}
	err = quickstart(exe, cli, func(cli, repo, exe string, env []string) error {
		c := exec.Command("python", "-B", "scripts/codex_smoke.py", cli, repo, exe)
		c.Env = env
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		return c.Run()
	})
	if err != nil {
		t.Fatal(err)
	}
}
