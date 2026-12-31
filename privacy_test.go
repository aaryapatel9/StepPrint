package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivacyCLI(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "stepprint.exe")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	home := filepath.Join(root, "data")
	temp := filepath.Join(root, "temp")
	repo, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{home, temp} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("STEPPRINT_HOME", home)
	for _, key := range []string{"TEMP", "TMP", "TMPDIR", "SQLITE_TMPDIR"} {
		t.Setenv(key, temp)
	}
	t.Setenv("CODEX_HOME", home)
	configPath := filepath.Join(home, "config.json")
	write := func(path, content string) {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, "hooks.json"), string(mustHooks(t, exe)))
	write(configPath, `{"Patterns":["DEMO_[A-Z]+"]}`)
	secrets := []string{"sk-FixtureCommand12345", "DEMO_OUTPUT", "ghp_FixtureBefore12345", "DEMO_AFTER", "sk-BoundaryMark12345"}
	check := func(label string, data []byte) {
		for _, secret := range append(secrets, "sk-Boundary") {
			if bytes.Contains(data, []byte(secret)) {
				t.Fatalf("secret in %s", label)
			}
		}
	}
	scan := func() {
		for _, dir := range []string{home, temp} {
			err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				data, err := os.ReadFile(path)
				if err == nil {
					check(d.Name(), data)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	run := func(input string, args ...string) string {
		cmd := exec.Command(exe, args...)
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		check(args[0], out)
		if err != nil {
			t.Fatal(args, err)
		}
		scan()
		return string(out)
	}
	ingest := func(hook, tool, id, command, output string) string {
		data, err := json.Marshal(map[string]any{"session_id": "privacy", "hook_event_name": hook, "cwd": repo, "tool_name": tool, "tool_use_id": id, "tool_input": map[string]string{"command": command}, "tool_response": map[string]any{"output": output}})
		if err != nil {
			t.Fatal(err)
		}
		return run(string(data), "ingest")
	}
	for _, hook := range []string{"PreToolUse", "PostToolUse"} {
		ingest(hook, "Bash", "shell", "echo "+secrets[0], "visible "+secrets[1])
		ingest(hook, "Bash", "boundary", "echo", strings.Repeat("x", 4080)+" "+secrets[4]+" "+strings.Repeat("z", 100))
	}
	for i, hook := range []string{"PreToolUse", "PostToolUse"} {
		write(filepath.Join(repo, "sample.txt"), []string{"old ", "new "}[i]+secrets[i+2]+"\n")
		ingest(hook, "apply_patch", "patch", "*** Update File: sample.txt", "")
	}
	timeline := run("", "show", "privacy")
	if !strings.Contains(timeline, "visible [REDACTED]") || !strings.Contains(timeline, "echo [REDACTED]") || !strings.Contains(timeline, "[truncated]") || !strings.Contains(timeline, "[REDACTED] [truncated]") {
		t.Fatal("missing masked command or boundary output")
	}
	diff := run("", "diff", "6")
	if !strings.Contains(diff, "-old [REDACTED]") || !strings.Contains(diff, "+new [REDACTED]") {
		t.Fatal("missing redacted snapshots")
	}

	for i, fixture := range []struct{ name, body, reason string }{
		{".env", "DEMO_AFTER", "sensitive file"},
		{"large.txt", strings.Repeat("x", 1<<20+1), "snapshot too large"},
		{"binary.dat", "DEMO_AFTER\x00", "binary file"},
	} {
		write(filepath.Join(repo, fixture.name), fixture.body)
		for _, hook := range []string{"PreToolUse", "PostToolUse"} {
			ingest(hook, "apply_patch", fixture.name, "*** Update File: "+fixture.name, "")
		}
		if !strings.Contains(run("", "show", "privacy"), fixture.reason) {
			t.Fatalf("missing reason for fixture %d", i)
		}
	}
	if !strings.Contains(run("", "doctor"), "OK SQLite") {
		t.Fatal("doctor failed")
	}
	db, err := sql.Open("sqlite", filepath.Join(home, "stepprint.db"))
	if err != nil {
		t.Fatal(err)
	}
	resultRow, err := db.Exec("INSERT INTO events(session,path,call_id,hook,created,payload) VALUES('legacy','sample.txt','legacy','PostToolUse',0,?)", []byte(`{"Session":"legacy","Hook":"PostToolUse","Tool":"apply_patch","Path":"sample.txt","Before":"old [REDACTED]\n","After":"new [REDACTED]\n"}`))
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	id, err := resultRow.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	legacy := run("", "diff", fmt.Sprint(id))
	if strings.SplitN(legacy, "\n", 2)[1] != strings.SplitN(diff, "\n", 2)[1] || !strings.Contains(legacy, "unknown") {
		t.Fatal("legacy diff changed")
	}
	write(configPath, `{"Patterns":["PRIVATE_RULE("]}`)
	diagnostic := ingest("PreToolUse", "Bash", "bad", "echo never-store-this", "")
	if !strings.Contains(diagnostic, "invalid redaction pattern") || strings.Contains(diagnostic, "PRIVATE_RULE") {
		t.Fatal("unsafe or missing warning")
	}
	if strings.Contains(run("", "show", "privacy"), "never-store-this") {
		t.Fatal("invalid rules allowed recording")
	}

	write(configPath, "{}")
	result := run("", "doctor")
	if !strings.Contains(result, "Last recording warning:") || !strings.Contains(result, "invalid redaction pattern") || strings.Contains(result, "PRIVATE_RULE") {
		t.Fatal("missing private warning")
	}
}

func mustHooks(t *testing.T, exe string) []byte {
	data, err := exec.Command(exe, "hooks").Output()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDoctorRejectsMissingHooksAndBadRules(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	if checkHooks(dir, "stepprint") {
		t.Fatal("missing hook configuration accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"Patterns":["("]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := doctor(dir); err == nil {
		t.Fatal("invalid configuration passed")
	}
	if err := os.WriteFile(filepath.Join(dir, "stepprint.db"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "config.json")); err != nil {
		t.Fatal(err)
	}
	if err := doctor(dir); err == nil {
		t.Fatal("broken database passed")
	}
}
