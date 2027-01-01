package codex

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestPatch(t *testing.T) {
	cwd := t.TempDir()
	check := func(t *testing.T, patch string, names ...string) {
		t.Helper()
		for _, key := range []string{"command", "patch"} {
			t.Run(key, func(t *testing.T) {
				data, err := json.Marshal(map[string]any{
					"cwd": cwd, "session_id": "s", "hook_event_name": "PreToolUse",
					"tool_name": "apply_patch", "tool_use_id": "c", "tool_input": map[string]string{key: patch},
				})
				if err != nil {
					t.Fatal(err)
				}
				events, err := Parse(data)
				if err != nil {
					t.Fatal(err)
				}
				if len(events) != len(names) {
					t.Fatalf("got %d events, want %d", len(events), len(names))
				}
				for i, name := range names {
					if want := filepath.Join(cwd, name); events[i].Path != want {
						t.Errorf("event %d: path = %q, want %q", i, events[i].Path, want)
					}
					if events[i].Detail != "" {
						t.Errorf("event %d: expected empty patch detail", i)
					}
				}
			})
		}
	}

	t.Run("move add delete", func(t *testing.T) {
		patch := "*** Begin Patch\n*** Update File: a.txt\n*** Move to: b.txt\n@@\n-private\n+public\n*** Add File: c.txt\n+hello\n*** Delete File: d.txt\n*** End Patch"
		check(t, patch, "a.txt", "b.txt", "c.txt", "d.txt")
	})

	t.Run("CRLF repeated paths", func(t *testing.T) {
		patch := strings.Join([]string{
			"*** Begin Patch",
			"*** Update File: notes/release plan.md",
			"@@", "-draft", "+review",
			"*** Add File: agenda.txt",
			"+meeting",
			"*** Update File: notes/release plan.md",
			"@@", "-review", "+approved",
			"*** Update File: ./notes/release plan.md",
			"@@", "-approved", "+published",
			"*** End Patch",
		}, "\r\n")
		check(t, patch, filepath.Join("notes", "release plan.md"), "agenda.txt")
	})
}

func TestShell(t *testing.T) {
	events, err := Parse([]byte(`{"session_id":"s","hook_event_name":"PostToolUse","tool_name":"Bash","tool_use_id":"c","tool_input":{"command":"go test"},"tool_response":{"exit_code":1,"output":"FAIL"}}`))
	if err != nil || events[0].Status != "failed" || events[0].Detail != "go test\nFAIL" {
		t.Fatal(events, err)
	}
}

func TestPrivacy(t *testing.T) {
	for _, raw := range []string{
		`{"session_id":"s","hook_event_name":"UserPromptSubmit","prompt":"private"}`,
		`{"session_id":"s","hook_event_name":"Stop","last_assistant_message":"private"}`,
		`{"session_id":"s","hook_event_name":"PreToolUse","tool_name":"apply_patch","tool_input":{"command":"*** Add File: ../outside"}}`,
		`{"session_id":"s","hook_event_name":"PreToolUse","tool_name":"apply_patch","tool_target_is_remote":true,"tool_input":{"command":"*** Add File: private"}}`,
	} {
		events, err := Parse([]byte(raw))
		if err != nil || events[0].Detail != "" || events[0].Path != "" {
			t.Fatal(events, err)
		}
	}
	if _, err := Parse([]byte("{}")); err == nil {
		t.Fatal("empty payload accepted")
	}
}

func TestShellPatchPrivacy(t *testing.T) {
	events, err := Parse([]byte(`{"session_id":"s","hook_event_name":"PreToolUse","tool_name":"Bash","tool_use_id":"c","tool_input":{"command":"apply_patch <<PATCH\n*** Begin Patch\n*** Add File: a\n+private\n*** End Patch\nPATCH"}}`))
	if err != nil || events[0].Detail != "apply_patch <<PATCH [patch omitted]" {
		t.Fatal(events, err)
	}
}
