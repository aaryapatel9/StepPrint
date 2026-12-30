package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pmezard/go-difflib/difflib"
	"github.com/spf13/cobra"
	"stepprint/internal/claude"
	"stepprint/internal/privacy"
	"stepprint/internal/store"
)

type config struct {
	Patterns    []string
	Days, MaxMB int
}

func git(cwd string, args ...string) string {
	if cwd == "" {
		return ""
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = cwd
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

func record(input io.Reader, db *store.Store, c config) error {
	data, err := io.ReadAll(io.LimitReader(input, 16<<20+1))
	if err != nil || len(data) > 16<<20 {
		return errors.New("invalid or oversized hook")
	}
	e, err := claude.Parse(data)
	if err != nil {
		return err
	}
	r, err := privacy.New(c.Patterns)
	if err != nil {
		return errors.New("invalid redaction pattern")
	}
	e.Repo = git(e.Cwd, "rev-parse", "--show-toplevel")
	e.Commit = git(e.Cwd, "rev-parse", "--verify", "HEAD")
	e.Branch = git(e.Cwd, "branch", "--show-current")
	if e.Path != "" && !filepath.IsAbs(e.Path) && filepath.IsAbs(e.Cwd) {
		e.Path = filepath.Join(e.Cwd, e.Path)
	}
	switch e.Tool {
	case "Edit", "Write", "NotebookEdit", "MultiEdit":
		if !filepath.IsAbs(e.Path) {
			e.Gap = "unresolved path"
		} else if e.Hook == "PreToolUse" {
			e.Before, e.Gap = r.Snapshot(e.Path)
		} else {
			e.After, e.Gap = r.Snapshot(e.Path)
		}
	case "Bash", "PowerShell":
		e.Gap = "shell file effects untracked"
	}
	for _, field := range []*string{&e.Detail, &e.Path, &e.Session, &e.Tool, &e.CallID, &e.Cwd, &e.Repo, &e.Branch, &e.Version, &e.Commit} {
		*field = r.Mask(*field)
	}
	if len(e.Detail) > 4096 {
		e.Detail = e.Detail[:4096] + " [truncated]"
		e.Gap = strings.TrimSpace(e.Gap + " output truncated")
	}
	if err = db.Add(e); err != nil {
		return err
	}
	if e.Hook == "SessionEnd" {
		return db.Retain(c.Days, c.MaxMB)
	}
	return nil
}

func hooks() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.ContainsAny(exe, "\"$\x60%\r\n") {
		return errors.New("install in a simpler path")
	}
	groups := map[string]any{}
	for _, name := range strings.Fields("SessionStart UserPromptSubmit PreToolUse PostToolUse PostToolUseFailure Stop SessionEnd") {
		groups[name] = []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": fmt.Sprintf("\"%s\" ingest", filepath.ToSlash(exe))}}}}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"hooks": groups})
}

func run(cmd *cobra.Command, args []string) error {
	if cmd.Name() == "hooks" {
		return hooks()
	}
	dir := os.Getenv("STEPPRINT_HOME")
	if dir == "" {
		base, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(base, ".stepprint")
	}
	db, err := store.Open(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	switch cmd.Name() {
	case "ingest":
		c := config{Days: 30, MaxMB: 512}
		data, err := os.ReadFile(filepath.Join(dir, "config.json"))
		if err == nil {
			if json.Unmarshal(data, &c) != nil || c.Days < 0 || c.MaxMB < 0 {
				return errors.New("invalid config.json")
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		return record(os.Stdin, db, c)
	case "purge":
		return db.Purge(args[0])
	case "diff":
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return err
		}
		e, err := db.Get(id)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(e.Hook, "PostToolUse") || e.Path == "" || e.Tool == "Read" {
			return errors.New("choose a completed file edit")
		}
		if e.Gap != "" {
			return errors.New(e.Gap)
		}
		d, err := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
			A: diffLines(e.Before), B: diffLines(e.After),
			FromFile: "before/" + filepath.Base(e.Path), ToFile: "after/" + filepath.Base(e.Path), Context: 3})
		fmt.Print(d)
		return err
	}
	session := ""
	if len(args) > 0 {
		session = args[0]
	}
	path, _ := cmd.Flags().GetString("path")
	if cmd.Name() == "find" {
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return err
		}
	}
	events, err := db.Events(session, path)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range events {
		if cmd.Name() == "list" {
			if !seen[e.Session] {
				fmt.Println(e.Session, e.Time, e.Repo)
			}
			seen[e.Session] = true
			continue
		}
		fmt.Printf("%d %s %s %s %s %s %s %q\n", e.ID, e.Time, e.Session, e.Hook, e.Tool, e.Status, e.Path, e.Detail)
		if e.Gap != "" {
			fmt.Println("  !", e.Gap)
		}
	}
	if cmd.Name() == "show" {
		fmt.Println("Claude hooks only. Prompt and response text omitted. Shell writes may be missed.")
	}
	return nil
}

func diffLines(content string) []string {
	if content == "" {
		return nil
	}
	return difflib.SplitLines(strings.TrimSuffix(content, "\n"))
}

func main() {
	root := &cobra.Command{Use: "stepprint", Short: "See the steps behind the diff", SilenceUsage: true, SilenceErrors: true}
	for _, spec := range []string{"hooks", "ingest", "list", "show SESSION", "diff EVENT", "find", "purge SESSION"} {
		cmd := &cobra.Command{Use: spec, Args: cobra.ExactArgs(len(strings.Fields(spec)) - 1), RunE: run}
		if spec == "find" {
			cmd.Flags().String("path", "", "file to investigate")
			_ = cmd.MarkFlagRequired("path")
		}
		root.AddCommand(cmd)
	}
	if err := root.Execute(); err != nil {
		if len(os.Args) > 1 && os.Args[1] == "ingest" {
			fmt.Fprintln(os.Stderr, "StepPrint could not record this event")
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
