// Package codex translates Codex CLI hook deliveries to local timeline events.
package codex

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"stepprint/internal/model"
)

type payload struct {
	Session string `json:"session_id"`
	Hook    string `json:"hook_event_name"`
	Cwd     string `json:"cwd"`
	Tool    string `json:"tool_name"`
	Call    string `json:"tool_use_id"`
	Remote  bool   `json:"tool_target_is_remote"`
	Input   struct {
		Command string `json:"command"`
		Patch   string `json:"patch"`
	} `json:"tool_input"`
	Response json.RawMessage `json:"tool_response"`
}

var invalid = errors.New("invalid Codex hook")

func Parse(data []byte) ([]model.Event, error) {
	var p payload
	if json.Unmarshal(data, &p) != nil || strings.TrimSpace(p.Session) == "" {
		return nil, invalid
	}
	e := model.Event{Session: p.Session, Hook: p.Hook, Cwd: p.Cwd, Status: "recorded"}
	switch p.Hook {
	case "SessionStart", "UserPromptSubmit", "Stop", "SessionEnd", "PermissionRequest":
		if p.Hook == "PermissionRequest" {
			e.Tool = p.Tool
		}
		return []model.Event{e}, nil
	case "PreToolUse":
		e.Status = "pending"
	case "PostToolUse":
		e.Status = "completed"
	default:
		return nil, invalid
	}
	if p.Tool == "" {
		return nil, invalid
	}
	e.Tool, e.CallID = p.Tool, p.Call
	if p.Remote {
		e.Gap = "remote tool; no local snapshot"
		return []model.Event{e}, nil
	}
	switch e.Tool {
	case "Bash", "exec_command", "shell", "shell_command", "PowerShell":
		e.Detail = p.Input.Command
		// Codex can intercept a shell heredoc and dispatch a separate
		// apply_patch hook. Keep the patch body out of shell history too.
		if start, _, ok := strings.Cut(e.Detail, "*** Begin Patch"); ok {
			e.Detail = strings.TrimSpace(start) + " [patch omitted]"
		}
		e.Gap = "shell file effects untracked"
		if e.Hook == "PostToolUse" {
			e.Status = "exit-unknown"
			var result struct {
				Exit   *int   `json:"exit_code"`
				Output string `json:"output"`
			}
			if json.Unmarshal(p.Response, &result) == nil {
				if result.Exit != nil {
					e.Status = "success"
					if *result.Exit != 0 {
						e.Status = "failed"
					}
				}
				if result.Output != "" {
					e.Detail += "\n" + result.Output
				}
			}
		}
	case "apply_patch":
		patch := p.Input.Patch
		if patch == "" {
			patch = p.Input.Command
		}
		return files(e, patch), nil
	}
	return []model.Event{e}, nil
}

// Only parse patch headers. Never persist the raw patch or arbitrary tool arguments.
func files(e model.Event, patch string) []model.Event {
	var events []model.Event
	seen := map[string]bool{}
	for line := range strings.Lines(patch) {
		line = strings.TrimRight(line, "\r\n")
		for _, prefix := range []string{"*** Add File: ", "*** Update File: ", "*** Delete File: ", "*** Move to: "} {
			name, ok := strings.CutPrefix(line, prefix)
			if !ok || name == "" {
				continue
			}
			file := e
			if !filepath.IsAbs(name) {
				name = filepath.Join(e.Cwd, name)
			}
			name = filepath.Clean(name)
			if seen[name] {
				continue
			}
			seen[name] = true
			rel, err := filepath.Rel(e.Cwd, name)
			if !filepath.IsAbs(e.Cwd) || err != nil || !filepath.IsLocal(rel) || rel == "." {
				file.Gap = "patch path outside working directory or unresolved"
			} else {
				file.Path = name
			}
			events = append(events, file)
		}
	}
	if len(events) == 0 {
		e.Gap = "no recognized patch paths"
		return []model.Event{e}
	}
	return events
}
