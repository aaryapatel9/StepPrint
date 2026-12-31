package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitContext(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "nested repo")
	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	check := func(cwd string) {
		t.Helper()
		query := func(args ...string) string {
			cmd := exec.Command("git", args...)
			cmd.Dir = cwd
			out, _ := cmd.Output()
			return strings.TrimSpace(string(out))
		}
		repo, commit, branch := gitContext(cwd)
		if repo != query("rev-parse", "--show-toplevel") || commit != query("rev-parse", "--verify", "HEAD") || branch != query("branch", "--show-current") {
			t.Fatalf("unexpected metadata: %q %q %q", repo, commit, branch)
		}
	}
	check(root)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	runGit("init", "-q", "-b", "main")
	check(dir)
	runGit("-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "--no-gpg-sign", "-qm", "init")
	check(dir)
	runGit("checkout", "-qb", "feature/one")
	sub := filepath.Join(dir, "child")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	check(sub)
	runGit("checkout", "--detach", "-q")
	check(dir)
	if a, b, c := gitContext(""); a+b+c != "" {
		t.Fatal("empty cwd inherited recorder repo")
	}
}
