package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"stepprint/internal/model"
	"stepprint/internal/store"
	"strings"
	"testing"
)

func TestDiffLines(t *testing.T) {
	for input, want := range map[string]int{"": 0, "red\n": 1, "red\n\n": 2, "blue": 1} {
		if got := len(diffLines(input)); got != want {
			t.Errorf("diffLines(%q) produced %d lines, want %d", input, got, want)
		}
	}
}

func TestEdit(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	path := filepath.Join(dir, "sample.txt")
	for i, hook := range []string{"PreToolUse", "PostToolUse"} {
		content := []string{"old", "new"}[i]
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		payload, _ := json.Marshal(map[string]any{"session_id": "demo", "hook_event_name": hook, "cwd": dir, "tool_name": "apply_patch", "tool_use_id": "edit1", "tool_input": map[string]string{"command": "*** Begin Patch\n*** Update File: sample.txt\n@@\n-old\n+new\n*** End Patch"}})
		if err := record(strings.NewReader(string(payload)), db, config{}); err != nil {
			t.Fatal(err)
		}
	}
	e, err := db.Get(2)
	if err != nil || e.Before != "old" || e.After != "new" || e.Gap != "" {
		t.Fatalf("%+v %v", e, err)
	}
}

func TestMissingCompletion(t *testing.T) {
	shell := model.Event{ID: 1, Session: "s", Hook: "PreToolUse", Tool: "Bash", Detail: "apply_patch <<'PATCH' [patch omitted]"}
	pre := model.Event{Session: "s", Hook: "PreToolUse", Tool: "apply_patch", CallID: "patch", Path: "one"}
	post := pre
	post.ID, post.Hook = 7, "PostToolUse"
	second := post
	second.ID, second.Path = 8, "two"
	if got := missingCompletion([]model.Event{shell, pre, post, second}); !strings.Contains(got, "Next patch diff IDs: 7, 8.") {
		t.Fatal(got)
	}
	for _, field := range []*string{&shell.Detail, &pre.CallID, &post.Session, &post.CallID, &post.Gap} {
		old := *field
		*field = "unrelated"
		if got := missingCompletion([]model.Event{shell, pre, post}); !strings.Contains(got, "Outcome unknown") {
			t.Fatal(got)
		}
		*field = old
	}
}

func TestEmptyFileHistory(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	path := filepath.Join(dir, "empty.txt")
	for i, hook := range []string{"PreToolUse", "PostToolUse", "PreToolUse", "PostToolUse"} {
		if i == 1 {
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if i == 3 {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		data, _ := json.Marshal(map[string]any{"session_id": "s", "hook_event_name": hook, "cwd": dir, "tool_name": "apply_patch", "tool_use_id": []string{"create", "remove"}[i/2], "tool_input": map[string]string{"command": "*** Update File: empty.txt"}})
		if err := record(strings.NewReader(string(data)), db, config{}); err != nil {
			t.Fatal(err)
		}
	}
	created, err := db.Get(2)
	if err != nil || fileState(created) != "Created empty.txt" || created.AfterHash != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatal(created, err)
	}
	deleted, err := db.Get(4)
	if err != nil || fileState(deleted) != "Deleted empty.txt" || deleted.BeforeHash != created.AfterHash {
		t.Fatal(deleted, err)
	}
	if !strings.Contains(fileState(model.Event{}), "unknown") {
		t.Fatal("inferred legacy state")
	}
}
