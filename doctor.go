package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"stepprint/internal/privacy"
	"stepprint/internal/store"
	"time"
)

const warningFile = "last-ingest-warning.json"

type warning struct {
	Time   time.Time
	Reason string
}

// Never include event fields, paths, rule text or arbitrary error messages.
func warn(dir string, err error) {
	reason := "ingestion failed"
	if errors.Is(err, invalidRule) {
		reason = "invalid redaction pattern"
	}
	data, _ := json.Marshal(warning{time.Now().UTC(), reason})
	f, err := os.CreateTemp(dir, ".warning-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), filepath.Join(dir, warningFile))
	}
}

func checkHooks(dir, exe string) bool {
	var cfg struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct{ Type, Command string }
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "hooks.json"))
	if err != nil || json.Unmarshal(data, &cfg) != nil {
		return false
	}
	for _, event := range []string{"PreToolUse", "PostToolUse"} {
		found := false
		for _, group := range cfg.Hooks[event] {
			for _, h := range group.Hooks {
				if group.Matcher == "" && h.Type == "command" && h.Command == hookCommand(exe) {
					found = true
				}
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func doctor(dir string) error {
	reportCLI()
	failed := false
	report := func(ok bool, label string) {
		if ok {
			fmt.Println("OK", label)
		} else {
			failed = true
			fmt.Println("FAIL", label)
		}
	}
	c, err := loadConfig(dir)
	_, ruleErr := privacy.New(c.Patterns)
	report(err == nil && ruleErr == nil, "config.json and redaction patterns")
	db, err := store.Open(dir)
	if err == nil {
		err = db.Check()
		db.Close()
	}
	report(err == nil, "SQLite read and write access")
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		if base, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(base, ".codex")
		}
	}
	exe, err := os.Executable()
	report(err == nil && (checkHooks(".codex", exe) || (home != "" && checkHooks(home, exe))), "PreToolUse and PostToolUse in project or user hooks.json (review trust with /hooks)")
	data, err := os.ReadFile(filepath.Join(dir, warningFile))
	if err == nil {
		var w warning
		if json.Unmarshal(data, &w) == nil && (w.Reason == "invalid redaction pattern" || w.Reason == "ingestion failed") {
			fmt.Println("Last recording warning:", w.Time.UTC().Format(time.RFC3339), w.Reason)
		} else {
			fmt.Println("Unreadable recording warning")
		}
	} else if !os.IsNotExist(err) {
		fmt.Println("Cannot read recording warning")
	}
	if failed {
		return errors.New("StepPrint diagnostics failed")
	}
	return nil
}
