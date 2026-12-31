package codex

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestHookContract(t *testing.T) {
	data, err := os.ReadFile("hooks.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	fixtures := strings.Split(strings.TrimSpace(string(data)), "\n")
	expected := strings.Fields("SessionStart UserPromptSubmit PreToolUse PostToolUse PermissionRequest Stop SessionEnd")
	if len(fixtures) != len(expected) {
		t.Fatal("hook fixture count")
	}
	for i, line := range fixtures {
		rows, err := Parse([]byte(line))
		if err != nil || len(rows) != 1 || rows[0].Hook != expected[i] || rows[0].Session != "demo" {
			t.Fatal(line, err)
		}
		if i == 3 && rows[0].Status != "success" {
			t.Fatal(rows)
		}
		var payload map[string]any
		json.Unmarshal([]byte(line), &payload)
		delete(payload, "session_id")
		bad, _ := json.Marshal(payload)
		if _, err := Parse(bad); err == nil {
			t.Fatal("accepted missing session")
		}
	}
}
