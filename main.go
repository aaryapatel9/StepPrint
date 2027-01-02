package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pmezard/go-difflib/difflib"
	"github.com/spf13/cobra"
	"stepprint/internal/codex"
	"stepprint/internal/model"
	"stepprint/internal/privacy"
	"stepprint/internal/store"
)

var invalidRule = errors.New("invalid redaction pattern")

type config struct {
	Patterns    []string
	Days, MaxMB int
}

// Resolve metadata afresh on every delivery, including after branch switches.
func gitContext(cwd string) (repo, commit, branch string) {
	if cwd == "" {
		return
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel", "HEAD", "--abbrev-ref", "HEAD")
	cmd.Dir = cwd
	data, err := cmd.Output()
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) == 3 && err == nil {
		repo = strings.TrimSpace(lines[0])
		commit = strings.TrimSpace(lines[1])
		branch = strings.TrimSpace(lines[2])
		if branch == "HEAD" {
			branch = ""
		}
		return
	}
	// Unborn branches have a worktree and branch name but no commit.
	// A non-repository produces no root, so avoid launching more processes.
	if len(data) == 0 {
		return
	}
	query := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = cwd
		out, _ := cmd.Output()
		return strings.TrimSpace(string(out))
	}
	return query("rev-parse", "--show-toplevel"), query("rev-parse", "--verify", "HEAD"), query("branch", "--show-current")
}

func record(input io.Reader, db *store.Store, c config) error {
	data, err := io.ReadAll(io.LimitReader(input, 16<<20+1))
	if err != nil || len(data) > 16<<20 {
		return errors.New("invalid or oversized hook")
	}
	events, err := codex.Parse(data)
	if err != nil {
		return err
	}
	r, err := privacy.New(c.Patterns)
	if err != nil {
		return invalidRule
	}
	cwd := events[0].Cwd
	repo, commit, branch := gitContext(cwd)
	for i := range events {
		e := &events[i]
		e.Repo, e.Commit, e.Branch = repo, commit, branch
		if e.Tool == "apply_patch" && e.Gap == "" && (e.Hook == "PreToolUse" || e.Hook == "PostToolUse") {
			if !filepath.IsAbs(e.Path) {
				e.Gap = "unresolved path"
			} else if e.Hook == "PreToolUse" {
				e.Before, e.BeforeHash, e.Gap = r.Snapshot(e.Path)
			} else {
				e.After, e.AfterHash, e.Gap = r.Snapshot(e.Path)
			}
		}
		for _, field := range []*string{&e.Detail, &e.Path, &e.Session, &e.Tool, &e.CallID, &e.Cwd, &e.Repo, &e.Branch, &e.Version, &e.Commit} {
			*field = r.Mask(*field)
		}
		const maxDetailBytes = 4096
		if len(e.Detail) > maxDetailBytes {
			end := maxDetailBytes
			for !utf8.RuneStart(e.Detail[end]) {
				end--
			}
			e.Detail = e.Detail[:end] + " [truncated]"
			e.Gap = strings.TrimSpace(e.Gap + " output truncated")
		}
	}
	if err = db.AddBatch(events); err != nil {
		return err
	}
	if events[0].Hook == "SessionEnd" {
		return db.Retain(c.Days, c.MaxMB)
	}
	return nil
}

func hooks() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := validateHookPath(exe); err != nil {
		return err
	}
	return hookCommandJSON(exe)
}
func validateHookPath(exe string) error {
	if strings.ContainsAny(exe, "\"$\x60%\r\n") || strings.Contains(exe, "\\") && runtime.GOOS != "windows" {
		return errors.New("install in a simpler path")
	}
	return nil
}
func hookCommand(exe string) string {
	command := fmt.Sprintf("\"%s\" ingest", filepath.ToSlash(exe))
	if runtime.GOOS == "windows" {
		// Codex invokes Windows command hooks in PowerShell. A quoted path
		// without the call operator is a string expression.
		command = "& " + command
	}
	return command
}
func hookGroups(exe string) map[string][]any {
	command := hookCommand(exe)
	groups := map[string][]any{}
	for _, name := range strings.Fields("SessionStart UserPromptSubmit PreToolUse PostToolUse PermissionRequest Stop SessionEnd") {
		handler := map[string]any{"type": "command", "command": command}
		if name == "SessionEnd" {
			handler["timeout"] = 3
		}
		groups[name] = []any{map[string]any{"hooks": []any{handler}}}
	}
	return groups
}
func hookCommandJSON(exe string) error {
	groups := hookGroups(exe)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"hooks": groups})
}

func loadConfig(dir string) (config, error) {
	c := config{Days: 30, MaxMB: 512}
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err == nil {
		if json.Unmarshal(data, &c) != nil || c.Days < 0 || c.MaxMB < 0 {
			return c, errors.New("invalid config.json")
		}
	} else if !os.IsNotExist(err) {
		return c, err
	}
	return c, nil
}

func run(cmd *cobra.Command, args []string) (failure error) {
	if cmd.Name() == "init" || cmd.Name() == "uninstall" {
		preview, err := cmd.Flags().GetBool("dry-run")
		if err != nil {
			return err
		}
		return configureHooks(cmd.Name() == "uninstall", preview)
	}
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
	if cmd.Name() == "doctor" {
		return doctor(dir)
	}
	if cmd.Name() == "ingest" {
		defer func() {
			if failure != nil {
				warn(dir, failure)
			}
		}()
	}
	db, err := store.Open(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	switch cmd.Name() {
	case "ingest":
		c, err := loadConfig(dir)
		if err != nil {
			return err
		}
		return record(os.Stdin, db, c)
	case "cleanup":
		c, err := loadConfig(dir)
		if err != nil {
			return err
		}
		preview, err := cmd.Flags().GetBool("dry-run")
		if err != nil {
			return err
		}
		plan, err := db.Cleanup(c.Days, c.MaxMB, preview)
		if err != nil {
			return err
		}
		verb := "Removed"
		if preview {
			verb = "Would remove"
		}
		var bytes int64
		for _, item := range plan {
			fmt.Printf("%s %q (%s limit, %d payload bytes)\n", verb, item.Session, item.Reason, item.Bytes)
			bytes += item.Bytes
		}
		fmt.Printf("%s %d sessions, %d payload bytes. SQLite may reuse pages without shrinking the database file.\n", verb, len(plan), bytes)
		return nil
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
		if !strings.HasPrefix(e.Hook, "PostToolUse") || e.Path == "" || e.Tool != "apply_patch" {
			return errors.New("choose a completed file edit")
		}
		if e.Gap != "" {
			return errors.New(e.Gap)
		}
		d, err := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
			A: diffLines(e.Before), B: diffLines(e.After),
			FromFile: "before/" + filepath.Base(e.Path), ToFile: "after/" + filepath.Base(e.Path), Context: 3})
		fmt.Println(fileState(e))
		fmt.Print(d)
		return err
	}
	session := ""
	if len(args) > 0 {
		session = args[0]
	}
	path, _ := cmd.Flags().GetString("path")
	if cmd.Name() == "find" {
		if strings.TrimSpace(path) == "" {
			return errors.New("--path must not be empty or whitespace-only")
		}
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
	pending := map[[2]string]int64{}
	for _, e := range events {
		if cmd.Name() == "list" {
			if !seen[e.Session] {
				fmt.Println(e.Session, e.Time, e.Repo)
			}
			seen[e.Session] = true
			continue
		}
		if e.CallID != "" {
			key := [2]string{e.CallID, e.Path}
			if e.Hook == "PreToolUse" {
				pending[key] = e.ID
			} else if e.Hook == "PostToolUse" {
				delete(pending, key)
			}
		}
		fmt.Printf("%d %s %s %s %s %s %s %q\n", e.ID, e.Time, e.Session, e.Hook, e.Tool, e.Status, e.Path, e.Detail)
		if e.Gap != "" {
			fmt.Println("  !", e.Gap)
		}
	}
	if cmd.Name() == "show" {
		for i, e := range events {
			// Without a call ID, the store cannot pair a start with any completion.
			if e.Hook == "PreToolUse" && (e.CallID == "" || pending[[2]string{e.CallID, e.Path}] == e.ID) {
				fmt.Println("  !", missingCompletion(events[i:]))
			}
		}
		fmt.Println("Codex hooks only. Prompt and response text omitted. Shell writes may be missed.")
	}
	return nil
}

// Codex can intercept a patch heredoc and assign the patch its own tool ID.
// Point to the adjacent patch without inferring a shell exit code.
func missingCompletion(events []model.Event) string {
	shell := events[0]
	fallback := fmt.Sprintf("Event %d has no recorded completion. Outcome unknown.", shell.ID)
	if len(events) < 2 || shell.Tool != "Bash" || !strings.HasPrefix(shell.Detail, "apply_patch <<") || !strings.HasSuffix(shell.Detail, " [patch omitted]") {
		return fallback
	}
	patch := events[1]
	if patch.Tool != "apply_patch" || patch.Hook != "PreToolUse" || patch.Session != shell.Session || patch.CallID == "" {
		return fallback
	}
	var ids []string
	for _, e := range events[2:] {
		if e.Session == patch.Session && e.CallID == patch.CallID && e.Tool == "apply_patch" && e.Hook == "PostToolUse" && e.Gap == "" && e.Path != "" {
			ids = append(ids, strconv.FormatInt(e.ID, 10))
		}
	}
	if len(ids) == 0 {
		return fallback
	}
	return fmt.Sprintf("Event %d has no shell exit status. Next patch diff IDs: %s.", shell.ID, strings.Join(ids, ", "))
}

func fileState(e model.Event) string {
	switch {
	case e.BeforeHash == "" || e.AfterHash == "":
		return "File existence unknown (legacy snapshot)"
	case e.BeforeHash == "missing" && e.AfterHash == "missing":
		return "Absent before and after"
	case e.BeforeHash == "missing":
		return "Created " + filepath.Base(e.Path)
	case e.AfterHash == "missing":
		return "Deleted " + filepath.Base(e.Path)
	case e.BeforeHash == e.AfterHash:
		return "Stored content unchanged"
	default:
		return "Edited " + filepath.Base(e.Path)
	}
}

func diffLines(content string) []string {
	lines := strings.SplitAfter(content, "\n")
	last := len(lines) - 1
	if lines[last] == "" {
		return lines[:last]
	}
	// Keep the EOF marker with the unterminated line so hunk counts stay correct.
	lines[last] += "\n\\ No newline at end of file\n"
	return lines
}

func main() {
	root := &cobra.Command{Use: "stepprint", Short: "See the steps behind the diff", SilenceUsage: true, SilenceErrors: true}
	for _, spec := range []string{"init", "uninstall", "hooks", "doctor", "ingest", "list", "cleanup", "show SESSION", "diff EVENT", "find", "purge SESSION"} {
		cmd := &cobra.Command{Use: spec, Args: cobra.ExactArgs(len(strings.Fields(spec)) - 1), RunE: run}
		switch cmd.Name() {
		case "init", "uninstall":
			cmd.Short = "Add StepPrint hooks to this project"
			if cmd.Name() == "uninstall" {
				cmd.Short = "Remove StepPrint hooks from this project"
			}
			cmd.Flags().Bool("dry-run", false, "preview hook changes without writing")
		case "cleanup":
			cmd.Short = "Apply configured session age and size limits"
			cmd.Example = "  # Preview cleanup: report eligible sessions without removing recorded events\n  stepprint cleanup --dry-run"
			cmd.Flags().Bool("dry-run", false, "preview eligible sessions without removing events")
		case "list":
			cmd.Short = "List recorded sessions and their IDs"
			cmd.Example = "  stepprint list"
		case "show":
			cmd.Short = "Show events for a session ID"
			cmd.Example = "  stepprint show demo"
		case "diff":
			cmd.Short = "Show the diff for a completed edit by event ID"
			cmd.Example = "  stepprint diff 2"
		case "find":
			cmd.Short = "Find events for a file across sessions"
			cmd.Example = "  stepprint find --path color.txt"
			cmd.Flags().String("path", "", "file to investigate")
			_ = cmd.MarkFlagRequired("path")
		}
		root.AddCommand(cmd)
	}
	root.AddCommand(&cobra.Command{Use: "quickstart", Short: "Review a scripted local Codex edit in a temporary project", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		cli, err := codexCLI()
		if err != nil {
			return err
		}
		return quickstart(exe, cli, interactiveDemo)
	}})
	if err := root.Execute(); err != nil {
		if len(os.Args) > 1 && os.Args[1] == "ingest" {
			if errors.Is(err, invalidRule) {
				fmt.Fprintln(os.Stderr, "StepPrint skipped this event: invalid redaction pattern in config.json")
			} else {
				fmt.Fprintln(os.Stderr, "StepPrint could not record this event")
			}
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
