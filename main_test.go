package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"stepprint/internal/model"
	"stepprint/internal/store"
	"strings"
	"testing"

	"github.com/pmezard/go-difflib/difflib"
	"github.com/spf13/cobra"
)

func TestDiffLines(t *testing.T) {
	for input, want := range map[string]int{"": 0, "red\n": 1, "red\n\n": 2, "blue": 1} {
		if got := len(diffLines(input)); got != want {
			t.Errorf("diffLines(%q) produced %d lines, want %d", input, got, want)
		}
	}
}

func TestDiffFinalNewline(t *testing.T) {
	const marker = "\\ No newline at end of file\n"
	for _, tt := range []struct {
		name, before, after, want string
	}{
		{"add terminator", "red", "red\n", "@@ -1 +1 @@\n-red\n" + marker + "+red\n"},
		{"remove terminator", "red\n", "red", "@@ -1 +1 @@\n-red\n+red\n" + marker},
		{"ordinary edit", "red\n", "blue\n", "@@ -1 +1 @@\n-red\n+blue\n"},
		{"empty to blank line", "", "\n", "@@ -0,0 +1 @@\n+\n"},
		{"add blank line", "red\n", "red\n\n", "@@ -1 +1,2 @@\n red\n+\n"},
		{"unchanged unterminated line", "red", "red", ""},
		{"both empty", "", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
				A: diffLines(tt.before), B: diffLines(tt.after), Context: 3,
			})
			if err != nil || got != tt.want {
				t.Errorf("diff = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestFindRejectsBlankPath(t *testing.T) {
	t.Setenv("STEPPRINT_HOME", t.TempDir())
	for _, path := range []string{"", " \t "} {
		cmd := &cobra.Command{Use: "find", RunE: run, SilenceUsage: true, SilenceErrors: true}
		cmd.Flags().String("path", "", "file to investigate")
		cmd.SetArgs([]string{"--path", path})
		err := cmd.Execute()
		const want = "--path must not be empty or whitespace-only"
		if err == nil || err.Error() != want {
			t.Errorf("find --path %q returned %v, want %q", path, err, want)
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

func TestRecordDetailTruncation(t *testing.T) {
	const marker = " [truncated]"
	const gap = "shell file effects untracked"
	for _, tt := range []struct {
		name, suffix, wantSuffix, wantGap string
		asciiBytes                        int
	}{
		{"exact limit", "ర", "ర", gap, 4093},
		{"ASCII over limit", "ab", "a" + marker, gap + " output truncated", 4095},
		{"two-byte rune split", "é", marker, gap + " output truncated", 4095},
		{"three-byte rune split", "ర", marker, gap + " output truncated", 4095},
		{"four-byte rune split", "🙂", marker, gap + " output truncated", 4093},
		{"rune ends at limit", "రx", "ర" + marker, gap + " output truncated", 4093},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			prefix := strings.Repeat("a", tt.asciiBytes)
			payload := `{"session_id":"demo","hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"` + prefix + tt.suffix + `"}}`
			if err := record(strings.NewReader(payload), db, config{}); err != nil {
				t.Fatal(err)
			}
			event, err := db.Get(1)
			if err != nil {
				t.Fatal(err)
			}
			if event.Detail != prefix+tt.wantSuffix || event.Gap != tt.wantGap {
				t.Errorf("detail suffix = %q, gap = %q; want %q, %q", strings.TrimPrefix(event.Detail, prefix), event.Gap, tt.wantSuffix, tt.wantGap)
			}
		})
	}
}

func TestShowUnmatchedStarts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("STEPPRINT_HOME", dir)
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	events := []model.Event{
		{Session: "demo", Hook: "PreToolUse", Path: "same"},
		{Session: "demo", Hook: "PreToolUse", Path: "same"},
		{Session: "demo", Hook: "PostToolUse", Path: "same"},
		{Session: "demo", Hook: "PreToolUse", Path: "same", CallID: "matched"},
		{Session: "demo", Hook: "PostToolUse", Path: "same", CallID: "matched"},
		{Session: "demo", Hook: "PreToolUse", Path: "other", CallID: "unmatched"},
		{Session: "demo", Hook: "PostToolUse", Path: "same", CallID: "unmatched"},
	}
	if err := db.AddBatch(events); err != nil {
		t.Fatal(err)
	}
	out, err := os.CreateTemp(dir, "show")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	stdout := os.Stdout
	os.Stdout = out
	defer func() { os.Stdout = stdout }()
	if err := run(&cobra.Command{Use: "show"}, []string{"demo"}); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	var warnings []string
	for _, line := range strings.Split(string(output), "\n") {
		if strings.Contains(line, "no recorded completion") {
			warnings = append(warnings, line)
		}
	}
	want := []string{
		"  ! Event 1 has no recorded completion. Outcome unknown.",
		"  ! Event 2 has no recorded completion. Outcome unknown.",
		"  ! Event 6 has no recorded completion. Outcome unknown.",
	}
	if !slices.Equal(warnings, want) {
		t.Errorf("unmatched starts = %q, want %q", warnings, want)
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

func TestFileState(t *testing.T) {
	// SHA-256 of empty content; unlike "missing" or an absent legacy hash,
	// this represents a file that exists.
	const emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	const contentHash = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	tests := []struct {
		name, before, after, want string
	}{
		{"both missing", "missing", "missing", "Absent before and after"},
		{"create empty", "missing", emptyHash, "Created sample.txt"},
		{"delete empty", emptyHash, "missing", "Deleted sample.txt"},
		{"empty unchanged", emptyHash, emptyHash, "Stored content unchanged"},
		{"content unchanged", contentHash, contentHash, "Stored content unchanged"},
		{"add content", emptyHash, contentHash, "Edited sample.txt"},
		{"clear content", contentHash, emptyHash, "Edited sample.txt"},
		{"legacy both unknown", "", "", "File existence unknown (legacy snapshot)"},
		{"legacy before missing", "", "missing", "File existence unknown (legacy snapshot)"},
		{"legacy after missing", "missing", "", "File existence unknown (legacy snapshot)"},
		{"legacy before empty", "", emptyHash, "File existence unknown (legacy snapshot)"},
		{"legacy after empty", emptyHash, "", "File existence unknown (legacy snapshot)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := model.Event{
				Path:       filepath.Join("project", "sample.txt"),
				BeforeHash: tt.before,
				AfterHash:  tt.after,
			}
			if got := fileState(e); got != tt.want {
				t.Errorf("fileState(before=%q, after=%q) = %q, want %q", tt.before, tt.after, got, tt.want)
			}
		})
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

func TestDiffRejectsIncompleteEdit(t *testing.T) {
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
	if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{
		"session_id": "demo", "hook_event_name": "PreToolUse", "cwd": dir,
		"tool_name": "apply_patch", "tool_use_id": "edit1",
		"tool_input": map[string]string{"command": "*** Begin Patch\n*** Update File: sample.txt\n@@\n-before\n+after\n*** End Patch"},
	})
	if err := record(strings.NewReader(string(payload)), db, config{}); err != nil {
		t.Fatal(err)
	}

	t.Setenv("STEPPRINT_HOME", dir)
	cmd := &cobra.Command{Use: "diff EVENT", Args: cobra.ExactArgs(1), RunE: run, SilenceUsage: true, SilenceErrors: true}
	cmd.SetArgs([]string{"1"})
	err = cmd.Execute()
	if err == nil || err.Error() != "choose a completed file edit" {
		t.Fatalf("diff on incomplete PreToolUse: %v", err)
	}
}
