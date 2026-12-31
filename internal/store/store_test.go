package store

import (
	"strings"
	"testing"

	"stepprint/internal/model"
)

func TestHistory(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	pre := model.Event{Session: "s", Hook: "PreToolUse", Tool: "Write", Path: "x", CallID: "c", Before: "original"}
	other := pre
	other.Session, other.Before = "other", "unrelated"
	post := pre
	post.Hook, post.Before, post.After = "PostToolUse", "", "updated"
	for _, e := range []model.Event{pre, other, post} {
		if err := s.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.Events("s", "x")
	if err != nil || len(rows) != 2 || rows[1].Before != pre.Before || rows[1].ID <= rows[0].ID {
		t.Fatalf("rows: %+v, %v", rows, err)
	}
	if err := s.Purge("s"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(rows[1].ID); err == nil {
		t.Fatal("purged event still available")
	}
	left, err := s.Events("", "")
	if err != nil || len(left) != 1 || left[0].Session != "other" {
		t.Fatalf("remaining: %+v, %v", left, err)
	}
}

func TestRetention(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, e := range []model.Event{
		{Session: "old", Hook: "Stop", Time: "2001-01-01T00:00:00Z"},
		{Session: "large", Hook: "Stop", Detail: strings.Repeat("a", 1<<20)},
		{Session: "recent", Hook: "Stop"},
	} {
		if err := s.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	for i, limits := range [][2]int{{1, 0}, {0, 1}} {
		if err := s.Retain(limits[0], limits[1]); err != nil {
			t.Fatal(err)
		}
		rows, err := s.Events("", "")
		if err != nil || len(rows) != 2-i || rows[len(rows)-1].Session != "recent" {
			t.Fatalf("retained: %d events, %v", len(rows), err)
		}
	}
}
func TestMultiFileCall(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, hook := range []string{"PreToolUse", "PostToolUse"} {
		for _, path := range []string{"a", "b"} {
			e := model.Event{Session: "s", CallID: "patch", Hook: hook, Path: path, Tool: "apply_patch"}
			if hook == "PreToolUse" {
				e.Before = "before " + path
			}
			if err := db.Add(e); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, path := range []string{"a", "b"} {
		rows, err := db.Events("s", path)
		if err != nil || len(rows) != 2 || rows[1].Before != "before "+path || rows[1].Gap != "" {
			t.Fatal(rows, err)
		}
	}
}

func TestRetentionDuringRecording(t *testing.T) {
	dir := t.TempDir()
	writer, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	cleaner, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cleaner.Close()
	add := func(session, stamp, hook string) error {
		return writer.Add(model.Event{Session: session, Time: stamp, Hook: hook, Tool: "apply_patch", CallID: "c", Path: "x", Before: "red", After: "blue"})
	}
	if err := add("expired", "2000-01-01T00:00:00Z", "Stop"); err != nil {
		t.Fatal(err)
	}
	if err := add("active", "", "PreToolUse"); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	go func() { <-start; done <- cleaner.Retain(1, 1) }()
	go func() { <-start; done <- add("active", "", "PostToolUse") }()
	close(start)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	rows, err := writer.Events("", "")
	if err != nil || len(rows) != 2 || rows[1].Before != "red" || rows[1].After != "blue" || rows[1].Gap != "" {
		t.Fatal(rows, err)
	}
}

func TestCleanupMixedLimits(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, e := range []model.Event{
		{Session: "small", Hook: "Stop"},
		{Session: "big", Hook: "Stop", Detail: strings.Repeat("a", 1<<20)},
		{Session: "expired", Hook: "Stop", Time: "2000-01-01T00:00:00Z", Detail: strings.Repeat("b", 1<<20)},
		{Session: "current", Hook: "Stop"},
	} {
		if err := db.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	for _, preview := range []bool{true, false} {
		plan, err := db.Cleanup(1, 1, preview)
		if err != nil || len(plan) != 3 || plan[0].Reason != "age" || plan[1].Reason != "size" || plan[2].Session != "small" || plan[1].Bytes <= 1<<20 {
			t.Fatal(plan, err)
		}
	}
	if err := db.Retain(0, 0); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Events("", "")
	if err != nil || len(rows) != 1 || rows[0].Session != "current" {
		t.Fatal(rows, err)
	}
}
