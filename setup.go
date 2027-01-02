package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type object = map[string]any

func editHooks(data []byte, exe string, remove bool) ([]byte, int, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	doc := object{}
	if len(data) > 0 {
		if !json.Valid(data) {
			return nil, 0, errors.New("invalid hooks.json")
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if decoder.Decode(&doc) != nil || doc == nil {
			return nil, 0, errors.New("expected a JSON object")
		}
	}
	if _, exists := doc["hooks"]; !exists {
		doc["hooks"] = object{}
	}
	groups, ok := doc["hooks"].(object)
	if !ok {
		return nil, 0, errors.New("expected hooks object")
	}
	changes := 0
	for event, want := range hookGroups(exe) {
		if _, ok := groups[event]; !ok {
			if !remove {
				groups[event] = want
				changes++
			}
			continue
		}
		list, ok := groups[event].([]any)
		if !ok {
			return nil, 0, fmt.Errorf("expected array for %s", event)
		}
		if len(list) == 0 && remove {
			continue
		}
		var kept []any
		found := false
		for _, raw := range list {
			group, ok := raw.(object)
			if !ok {
				return nil, 0, fmt.Errorf("invalid group for %s", event)
			}
			handlers, ok := group["hooks"].([]any)
			if !ok {
				return nil, 0, fmt.Errorf("invalid handlers for %s", event)
			}
			rest := []any{}
			for _, entry := range handlers {
				handler, ok := entry.(object)
				if !ok {
					return nil, 0, fmt.Errorf("invalid handler for %s", event)
				}
				if handler["type"] == "command" && handler["command"] == hookCommand(exe) {
					if remove {
						changes++
						continue
					}
					if group["matcher"] == nil || group["matcher"] == "" {
						found = true
					}
				}
				rest = append(rest, entry)
			}
			if len(rest) != len(handlers) {
				if len(rest) == 0 {
					continue
				}
				group["hooks"] = rest
			}
			kept = append(kept, group)
		}
		if !remove && !found {
			kept = append(kept, want...)
			changes++
		}
		if len(kept) == 0 && len(list) > 0 {
			delete(groups, event)
		} else if len(kept) > 0 {
			groups[event] = kept
		}
	}
	if changes == 0 {
		return data, 0, nil
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	return append(out, '\n'), changes, err
}

func configureHooks(remove, preview bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := validateHookPath(exe); err != nil {
		return err
	}
	dir := ".codex"
	path := filepath.Join(dir, "hooks.json")
	for _, name := range []string{dir, path} {
		info, err := os.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || (name == path && !info.Mode().IsRegular()) {
			return errors.New("refusing linked or special hook path")
		}
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && len(data) == 0 {
		return errors.New("empty hooks.json")
	}
	out, count, err := editHooks(data, exe, remove)
	if err != nil {
		return err
	}
	if count == 0 {
		fmt.Println("No hook changes needed.")
		return nil
	}
	verb := "add"
	if remove {
		verb = "remove"
	}
	fmt.Printf("%s: %s %d entries for %q\n", path, verb, count, hookCommand(exe))
	if preview {
		return nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".stepprint-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(out)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	current, err := os.ReadFile(path)
	if (err != nil && !os.IsNotExist(err)) || !bytes.Equal(data, current) || (data == nil && err == nil) {
		return errors.New("hooks.json changed; retry setup")
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	if !remove {
		fmt.Println("Review and enable StepPrint with /hooks in Codex.")
	}
	return nil
}
