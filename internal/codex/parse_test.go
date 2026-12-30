package codex

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestPatch(t *testing.T) {
	cwd := t.TempDir()
	patch := "*** Begin Patch\n*** Update File: a.txt\n*** Move to: b.txt\n@@\n-private\n+public\n*** Add File: c.txt\n+hello\n*** Delete File: d.txt\n*** End Patch"
	for _, key := range []string{"command", "patch"} {
		data, _ := json.Marshal(map[string]any{"cwd": cwd, "session_id": "s", "hook_event_name": "PreToolUse", "tool_name": "apply_patch", "tool_use_id": "c", "tool_input": map[string]string{key: patch}})
		events, err := Parse(data)
		if err != nil || len(events) != 4 {
			t.Fatal(events, err)
		}
		for i, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
			if events[i].Path != filepath.Join(cwd, name) || events[i].Detail != "" {
				t.Fatal(events[i])
			}
		}
	}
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
