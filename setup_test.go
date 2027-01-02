package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHookCommandHelp(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "stepprint.exe")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	const add = "Add StepPrint hooks to this project"
	const remove = "Remove StepPrint hooks from this project"
	for _, tc := range []struct {
		args, want []string
	}{
		{[]string{"--help"}, []string{"init " + add, "uninstall " + remove}},
		{[]string{"init", "--help"}, []string{add, "--dry-run"}},
		{[]string{"uninstall", "--help"}, []string{remove, "--dry-run"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			out, err := exec.Command(exe, tc.args...).CombinedOutput()
			if err != nil {
				t.Fatal(err, string(out))
			}
			help := strings.Join(strings.Fields(string(out)), " ")
			for _, want := range tc.want {
				if !strings.Contains(help, want) {
					t.Errorf("help lacks %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestHookRoundTrip(t *testing.T) {
	original := []byte(`{"meta":123456789012345678901,"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"other"}]}],"Other":[]}}`)
	path := "/path with spaces/stepprint"
	installed, n, err := editHooks(original, path, false)
	if err != nil || n != 7 {
		t.Fatal(n, err)
	}
	again, n, err := editHooks(installed, path, false)
	if err != nil || n != 0 || string(again) != string(installed) {
		t.Fatal(n, err)
	}
	restored, n, err := editHooks(installed, path, true)
	if err != nil || n != 7 || !strings.Contains(string(restored), "123456789012345678901") {
		t.Fatal(n, err)
	}
	var doc struct{ Hooks map[string][]any }
	if json.Unmarshal(restored, &doc) != nil || len(doc.Hooks) != 2 || len(doc.Hooks["PreToolUse"]) != 1 || !strings.Contains(string(restored), "other") {
		t.Fatal(string(restored))
	}
}

func TestRejectInvalidHooks(t *testing.T) {
	for _, raw := range []string{"null", "{", `{"hooks":null}`, `{"hooks":{"Stop":{}}}`, `{"hooks":{"Stop":[{}]}}`} {
		if _, _, err := editHooks([]byte(raw), "exe", false); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestHookUTF8BOM(t *testing.T) {
	bom := []byte("\xef\xbb\xbf")
	withPrefix := func(b []byte) []byte { return append(append([]byte(nil), bom...), b...) }
	exe := "/path with spaces/stepprint"
	crlf := "{\r\n  \"meta\": 123456789012345678901,\r\n  \"hooks\": {\r\n    \"PreToolUse\": [\r\n      {\"hooks\": [{\"type\": \"command\", \"command\": \"other\"}]}\r\n    ]\r\n  }\r\n}\r\n"

	installed, n, err := editHooks(withPrefix([]byte(crlf)), exe, false)
	if err != nil || n != 7 {
		t.Fatalf("init with BOM and CRLF: n=%d, err=%v", n, err)
	}
	if bytes.HasPrefix(installed, bom) || !json.Valid(installed) {
		t.Fatalf("init did not write clean JSON without BOM: %q", installed)
	}
	var doc map[string]any
	decoder := json.NewDecoder(bytes.NewReader(installed))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil || doc["meta"] != json.Number("123456789012345678901") {
		t.Fatalf("meta number changed: %v, %v", doc["meta"], err)
	}

	installedCRLF := bytes.ReplaceAll(installed, []byte("\n"), []byte("\r\n"))
	again, n, err := editHooks(withPrefix(installedCRLF), exe, false)
	if err != nil || n != 0 {
		t.Fatalf("idempotent init with BOM: n=%d, err=%v (again=%q)", n, err, again)
	}

	restored, n, err := editHooks(withPrefix(installedCRLF), exe, true)
	if err != nil || n != 7 || bytes.HasPrefix(restored, bom) || !json.Valid(restored) {
		t.Fatalf("uninstall with BOM and CRLF: n=%d, err=%v, out=%q", n, err, restored)
	}
	if !strings.Contains(string(restored), "123456789012345678901") || !strings.Contains(string(restored), `"other"`) {
		t.Fatalf("uninstall lost existing settings: %s", restored)
	}

	for _, bad := range [][]byte{
		withPrefix(append(bom, []byte("{}")...)),
		withPrefix([]byte("null")),
		withPrefix([]byte("{")),
	} {
		if _, _, err := editHooks(bad, exe, false); err == nil {
			t.Fatalf("accepted invalid input after BOM strip: %q", bad)
		}
	}
}

func TestConfigureHooksUTF8BOM(t *testing.T) {
	bom := []byte("\xef\xbb\xbf")
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(".codex", 0o700); err != nil {
		t.Fatal(err)
	}
	raw := append(append([]byte(nil), bom...), []byte("{\r\n  \"hooks\": {}\r\n}\r\n")...)
	if err := os.WriteFile(filepath.Join(".codex", "hooks.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := configureHooks(false, false); err != nil {
		t.Fatalf("init with UTF-8 BOM: %v", err)
	}
	installed, err := os.ReadFile(filepath.Join(".codex", "hooks.json"))
	if err != nil || bytes.HasPrefix(installed, bom) || !json.Valid(installed) {
		t.Fatalf("installed hooks.json invalid or still has BOM: %v", err)
	}

	edited := append(append([]byte(nil), bom...), bytes.ReplaceAll(installed, []byte("\n"), []byte("\r\n"))...)
	if err := os.WriteFile(filepath.Join(".codex", "hooks.json"), edited, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := configureHooks(true, false); err != nil {
		t.Fatalf("uninstall with UTF-8 BOM: %v", err)
	}
	removed, err := os.ReadFile(filepath.Join(".codex", "hooks.json"))
	var doc map[string]any
	if err != nil || bytes.HasPrefix(removed, bom) || json.Unmarshal(removed, &doc) != nil {
		t.Fatalf("uninstalled hooks.json should be valid JSON without BOM: %v, %s", err, removed)
	}
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok || len(hooks) != 0 {
		t.Fatalf("uninstalled hooks.json should have empty hooks: %s", removed)
	}
}
