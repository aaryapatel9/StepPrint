package main

import (
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"stepprint/internal/model"
	"stepprint/internal/store"
	"strings"
	"testing"
)

func TestSessionRemoval(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "stepprint.exe")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	for _, mode := range []string{"age", "size", "purge"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("STEPPRINT_HOME", home)
			db, err := store.Open(home)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			add := func(session, hook, when, body string) {
				e := model.Event{Session: session, Hook: hook, CallID: "edit", Tool: "apply_patch", Path: "sample.txt", Time: when}
				if hook == "PreToolUse" {
					e.Before = body
				} else {
					e.After = body
				}
				if err := db.Add(e); err != nil {
					t.Fatal(err)
				}
			}
			// This session never sends SessionEnd.
			when := ""
			if mode == "age" {
				when = "2000-01-01T00:00:00Z"
			}
			add("lost", "PreToolUse", when, "private-before")
			add("lost", "PostToolUse", when, "private-after"+strings.Repeat("x", 600000))
			add("lost", "PreToolUse", when, strings.Repeat("y", 600000))
			add("keep", "PreToolUse", "2001-01-01T00:00:00Z", "red")
			add("keep", "PostToolUse", "", "blue")
			diff := func(id string) string {
				out, err := exec.Command(exe, "diff", id).CombinedOutput()
				if err != nil {
					t.Fatal(err, string(out))
				}
				return string(out)
			}
			if !strings.Contains(diff("2"), "private-before") {
				t.Fatal("missing initial snapshot")
			}
			saved := diff("5")
			if mode != "purge" {
				policy := map[string]string{"age": `{"Days":1,"MaxMB":0}`, "size": `{"Days":0,"MaxMB":1}`}
				if err := os.WriteFile(filepath.Join(home, "config.json"), []byte(policy[mode]), 0600); err != nil {
					t.Fatal(err)
				}
				preview, err := exec.Command(exe, "cleanup", "--dry-run").CombinedOutput()
				if err != nil || !strings.Contains(string(preview), mode+" limit") || !strings.Contains(string(preview), `"lost"`) || strings.Contains(string(preview), "keep") || !strings.Contains(diff("2"), "private-before") {
					t.Fatal(string(preview), err)
				}
				applied, err := exec.Command(exe, "cleanup").CombinedOutput()
				if err != nil || strings.ReplaceAll(string(preview), "Would remove", "Removed") != string(applied) {
					t.Fatal(string(applied), err)
				}
				again, err := exec.Command(exe, "cleanup").CombinedOutput()
				if err != nil || !strings.Contains(string(again), "Removed 0 sessions") {
					t.Fatal(string(again), err)
				}
			} else {
				err = exec.Command(exe, "purge", "lost").Run()
			}
			if err != nil {
				t.Fatal(err)
			}
			for id := int64(1); id <= 3; id++ {
				if _, err := db.Get(id); !errors.Is(err, sql.ErrNoRows) {
					t.Fatal("event still accessible", id, err)
				}
			}
			if err := exec.Command(exe, "diff", "2").Run(); err == nil {
				t.Fatal("deleted diff accessible")
			}
			rows, err := db.Events("", "sample.txt")
			if err != nil || len(rows) != 2 || diff("5") != saved {
				t.Fatal("retained session changed", err)
			}
		})
	}
}
