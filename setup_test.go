package main

import (
	"encoding/json"
	"strings"
	"testing"
)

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
