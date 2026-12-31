package store

import (
	"context"
	"database/sql/driver"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"
	"stepprint/internal/model"
)

func patchPair(hook string) []model.Event {
	var pair []model.Event
	for _, path := range []string{"a.txt", "b.txt"} {
		e := model.Event{Session: "live", Hook: hook, Tool: "apply_patch", Path: path, CallID: "two"}
		if hook == "PreToolUse" {
			e.Before = "old " + path
		} else {
			e.After = "new " + path
		}
		pair = append(pair, e)
	}
	return pair
}

// Only the child registers the blocking SQLite function. The parent terminates
// it while the first row is uncommitted, so no deferred rollback can run.
func TestCrashWriter(t *testing.T) {
	dir := os.Getenv("STEPPRINT_CRASH_FIXTURE")
	if dir == "" {
		t.Skip("child process only")
	}
	ready := filepath.Join(dir, "ready")
	err := sqlite.RegisterScalarFunction("pause_after_insert", 0, func(_ *sqlite.FunctionContext, _ []driver.Value) (driver.Value, error) {
		if err := os.WriteFile(ready, []byte("ready"), 0600); err != nil {
			return nil, err
		}
		time.Sleep(time.Minute)
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.db.Exec("PRAGMA cache_size=1; CREATE TEMP TRIGGER pause AFTER INSERT ON events BEGIN SELECT pause_after_insert(); END;")
	if err != nil {
		t.Fatal(err)
	}
	pair := patchPair("PostToolUse")
	pair[0].After = strings.Repeat("x", 128<<10)
	t.Fatal("unexpected return", db.AddBatch(pair))
}

func TestCrashRecovery(t *testing.T) {
	dir := t.TempDir()
	open := func() *Store {
		db, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	for _, hook := range []string{"PreToolUse", "PostToolUse"} {
		e := model.Event{Session: "prior", Hook: hook, Tool: "apply_patch", CallID: "one", Path: "earlier", Before: "red", After: "blue"}
		if err := db.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.AddBatch(patchPair("PreToolUse")); err != nil {
		t.Fatal(err)
	}
	db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCrashWriter$")
	child.Env = append(os.Environ(), "STEPPRINT_CRASH_FIXTURE="+dir)
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if child.ProcessState == nil {
			child.Process.Kill()
			child.Wait()
		}
	}()
	for {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("child never reached first insert")
		case <-time.After(20 * time.Millisecond):
		}
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if child.Wait() == nil {
		t.Fatal("expected killed writer")
	}
	db = open()
	var result string
	if err := db.db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil || result != "ok" {
		t.Fatal(result, err)
	}
	prior, err := db.Get(2)
	if err != nil || prior.Before != "red" || prior.After != "blue" {
		t.Fatal(prior, err)
	}
	rows, err := db.Events("live", "")
	if err != nil || len(rows) != 2 || rows[0].Hook != "PreToolUse" || rows[1].Hook != "PreToolUse" {
		t.Fatal("partial completion", err)
	}
	if err := db.AddBatch(patchPair("PostToolUse")); err != nil {
		t.Fatal(err)
	}
	rows, err = db.Events("live", "")
	if err != nil || len(rows) != 4 {
		t.Fatal(err, len(rows))
	}
	for _, e := range rows[2:] {
		if e.Before != "old "+e.Path || e.After != "new "+e.Path || e.Gap != "" {
			t.Fatal(e)
		}
	}
}
