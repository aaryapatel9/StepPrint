// Package claude translates Claude Code hook payloads into StepPrint events.
package claude

import (
	"encoding/json"
	"errors"
	"strings"

	"stepprint/internal/model"
)

// Decode only the fields used by StepPrint. In particular, prompts, transcripts,
// model responses and the bodies of file reads and edits stay out of Detail.
type payload struct {
	Session string          `json:"session_id"`
	Hook    string          `json:"hook_event_name"`
	Tool    string          `json:"tool_name"`
	CallID  string          `json:"tool_use_id"`
	Cwd     string          `json:"cwd"`
	Version string          `json:"claude_code_version"`
	Input   json.RawMessage `json:"tool_input"`
	Result  json.RawMessage `json:"tool_response"`
	Error   string          `json:"error"`
}

var errInvalid = errors.New("invalid Claude Code hook payload")

// Parse handles one JSON object from hook stdin. The caller must redact
// sensitive fields (including commands and command output) before persistence.
func Parse(data []byte) (model.Event, error) {
	var p payload
	if json.Unmarshal(data, &p) != nil || strings.TrimSpace(p.Session) == "" {
		return model.Event{}, errInvalid
	}
	e := model.Event{
		Session: p.Session, Hook: p.Hook, Cwd: p.Cwd, Version: p.Version,
		Status: "recorded",
	}
	switch p.Hook {
	case "PreToolUse":
		e.Status = "pending"
	case "PostToolUse":
		e.Status = "success"
	case "PostToolUseFailure":
		e.Status = "failed"
	case "SessionStart", "UserPromptSubmit", "Stop", "SessionEnd":
		return e, nil
	default:
		return model.Event{}, errors.New("unsupported Claude Code hook")
	}
	if strings.TrimSpace(p.Tool) == "" {
		return model.Event{}, errInvalid
	}
	e.Tool, e.CallID = p.Tool, p.CallID
	switch p.Tool {
	case "Read", "Write", "Edit", "MultiEdit", "NotebookEdit":
		var input struct {
			File     string `json:"file_path"`
			Notebook string `json:"notebook_path"`
		}
		if json.Unmarshal(p.Input, &input) != nil {
			return model.Event{}, errInvalid
		}
		e.Path = input.File
		if p.Tool == "NotebookEdit" {
			e.Path = input.Notebook
		}
		if e.Path == "" {
			return model.Event{}, errInvalid
		}
	case "Bash", "PowerShell":
		var input struct {
			Command string `json:"command"`
		}
		if json.Unmarshal(p.Input, &input) != nil {
			return model.Event{}, errInvalid
		}
		e.Detail = input.Command
		switch p.Hook {
		case "PostToolUse":
			if output := commandOutput(p.Result); output != "" {
				e.Detail += "\n" + output
			}
		case "PostToolUseFailure":
			if p.Error != "" {
				e.Detail += "\n" + p.Error
			}
		}
	}
	return e, nil
}

func commandOutput(raw json.RawMessage) string {
	var result struct {
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
	}
	if json.Unmarshal(raw, &result) == nil {
		return strings.TrimSpace(result.Stdout + "\n" + result.Stderr)
	}
	var output string
	if json.Unmarshal(raw, &output) == nil {
		return output
	}
	return ""
}
