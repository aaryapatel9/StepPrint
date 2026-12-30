package claude

import (
	"testing"
)

func TestToolHooks(t *testing.T) {
	const common = `{"session_id":"abc","cwd":"/repo","tool_name":"Bash","tool_input":{"command":"go test"},"tool_use_id":"t1",`
	for _, tc := range []struct {
		hook, extra, status, detail string
	}{
		{"PreToolUse", "", "pending", "go test"},
		{"PostToolUse", `"tool_response":{"stdout":"pass","stderr":"warning"},`, "success", "go test\npass\nwarning"},
		{"PostToolUseFailure", `"error":"exit 1",`, "failed", "go test\nexit 1"},
	} {
		e, err := Parse([]byte(common + tc.extra + `"hook_event_name":"` + tc.hook + `"}`))
		if err != nil || e.Session != "abc" || e.CallID != "t1" || e.Cwd != "/repo" ||
			e.Tool != "Bash" || e.Status != tc.status || e.Detail != tc.detail {
			t.Errorf("%s: %+v, %v", tc.hook, e, err)
		}
	}
}

func TestFileAndPromptPrivacy(t *testing.T) {
	for _, raw := range []string{
		`{"session_id":"s","hook_event_name":"UserPromptSubmit","prompt":"private"}`,
		`{"session_id":"s","hook_event_name":"Stop","last_assistant_message":"private"}`,
		`{"session_id":"s","hook_event_name":"PostToolUse","tool_name":"Read","tool_input":{"file_path":"a"},"tool_response":{"content":"private"}}`,
		`{"session_id":"s","hook_event_name":"PreToolUse","tool_name":"Edit","tool_input":{"file_path":"a","new_string":"private"}}`,
	} {
		e, err := Parse([]byte(raw))
		if err != nil || e.Detail != "" || (e.Tool != "" && e.Path != "a") {
			t.Errorf("unexpected event %+v, %v", e, err)
		}
	}
}

func TestMalformed(t *testing.T) {
	for _, raw := range []string{`{`, `{}`, `{"session_id":"s","hook_event_name":"Unknown"}`, `{"session_id":"s","hook_event_name":"PreToolUse"}`} {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
