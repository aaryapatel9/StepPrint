package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"stepprint/internal/store"
)

const demoPrompt = "Change blue to green in sample.txt using apply_patch."
const demoPatch = "apply_patch <<'PATCH'\n*** Begin Patch\n*** Update File: sample.txt\n@@\n-blue\n+green\n*** End Patch\nPATCH"

// The response is fixed. Never execute instructions from a request body.
type demoProvider struct{ sent atomic.Bool }

func (p *demoProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.URL.Path == "/health" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != "POST" || r.URL.Path != "/v1/responses" {
		http.NotFound(w, r)
		return
	}
	if _, err := io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, 8<<20)); err != nil {
		http.Error(w, "bad request", 400)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	emit := func(kind string, fields map[string]any) {
		fields["type"] = kind
		data, _ := json.Marshal(fields)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data)
	}
	emit("response.created", map[string]any{"response": map[string]any{"id": "resp_demo", "status": "in_progress", "output": []any{}}})
	var item any = map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]string{"type": "output_text", "text": "Check the diff with StepPrint after /exit."}}}
	if p.sent.CompareAndSwap(false, true) {
		args, _ := json.Marshal(map[string]string{"cmd": demoPatch})
		item = map[string]string{"type": "function_call", "name": "exec_command", "call_id": "stepprint_edit", "arguments": string(args)}
	}
	emit("response.output_item.done", map[string]any{"output_index": 0, "item": item})
	emit("response.completed", map[string]any{"response": map[string]any{"id": "resp_demo", "status": "completed", "output": []any{item}}})
}

func demoEnv(home, db string) []string {
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(strings.ToUpper(entry), "=")
		if strings.HasPrefix(key, "OPENAI_") || strings.HasPrefix(key, "CHATGPT_") || strings.HasPrefix(key, "CODEX_") || key == "STEPPRINT_HOME" {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "CODEX_HOME="+home, "STEPPRINT_HOME="+db)
}

func interactiveDemo(cli, repo, exe string, env []string) error {
	fmt.Printf("Demo folder: %s\nReview the project hooks in /hooks. Each should run %s\n", repo, hookCommand(exe))
	fmt.Printf("Use only the local provider. If prompted to sign in, exit. Submit this once:\n\n%s\n\nThen type /exit to see the diff.\n", demoPrompt)
	args := []string{"--no-alt-screen", "-c", `model_provider="stepprint_local"`, "-m", "local", "-s", "workspace-write", "-a", "on-request"}
	if runtime.GOOS == "windows" {
		args = append(args, "--no-daemon")
	}
	cmd := exec.Command(cli, args...)
	cmd.Dir, cmd.Env = repo, env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Ctrl+C reaches both processes in the foreground group. Let Codex
	// handle cancellation so our deferred cleanup can run on exit.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	return cmd.Run()
}

func quickstart(exe, cli string, launch func(string, string, string, []string) error) (failure error) {
	start := time.Now()
	if err := validateHookPath(exe); err != nil {
		return err
	}
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("install Git on PATH and retry")
	}
	root, err := os.MkdirTemp("", "stepprint-")
	if err != nil {
		return err
	}
	defer func(dir string) {
		if err := os.RemoveAll(dir); err != nil {
			failure = errors.Join(failure, fmt.Errorf("remove temporary demo: %w", err))
		}
	}(root)
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	repo, home, dbDir := filepath.Join(root, "demo"), filepath.Join(root, "profile"), filepath.Join(root, "events")
	if err := os.Mkdir(home, 0700); err != nil {
		return err
	}
	env := demoEnv(home, dbDir)
	run := func(name string, args ...string) error {
		c := exec.Command(name, args...)
		c.Dir, c.Env = repo, env
		c.Stderr = os.Stderr
		if name == exe && len(args) > 0 && args[0] == "diff" {
			c.Stdout = os.Stdout
		}
		return c.Run()
	}
	if err := os.Mkdir(repo, 0700); err != nil {
		return err
	}
	if err := run("git", "init", "-q"); err != nil {
		return err
	}
	sample := filepath.Join(repo, "sample.txt")
	if err := os.WriteFile(sample, []byte("blue\n"), 0600); err != nil {
		return err
	}
	if err := run(exe, "init"); err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	provider := &demoProvider{}
	server := http.Server{Handler: provider, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	defer server.Close()
	go server.Serve(listener)
	client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	res, err := client.Get("http://" + listener.Addr().String() + "/health")
	if err != nil {
		return fmt.Errorf("localhost check: %w", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return errors.New("localhost readiness check failed")
	}

	project := repo
	windows := ""
	if runtime.GOOS == "windows" {
		project = strings.ToLower(repo)
		windows = "[windows]\nsandbox = \"unelevated\""
	}
	key, _ := json.Marshal(project)
	settings := fmt.Sprintf(`model_provider = "stepprint_local"
model = "local"
sandbox_mode = "workspace-write"
%s
[model_providers.stepprint_local]
name = "StepPrint local"
base_url = "http://%s/v1"
wire_api = "responses"
requires_openai_auth = false
request_max_retries = 0
stream_max_retries = 0
[features]
plugins = false
[analytics]
enabled = false
[projects.%s]
trust_level = "trusted"
`, windows, listener.Addr(), key)
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(settings), 0600); err != nil {
		return err
	}
	fmt.Println("Real Codex CLI, scripted localhost edit. No sign-in or credits required. Demo data is deleted on exit.")
	if err := launch(cli, repo, exe, env); err != nil {
		return err
	}
	if !provider.sent.Load() {
		return errors.New("no local edit requested; run quickstart again and submit the demo prompt")
	}
	content, err := os.ReadFile(sample)
	if err != nil || strings.TrimSpace(string(content)) != "green" {
		return errors.New("Codex did not complete the demo edit")
	}
	db, err := store.Open(dbDir)
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.Events("", "")
	if err != nil {
		return err
	}
	for _, e := range rows {
		if e.Hook == "PostToolUse" && e.Tool == "apply_patch" && e.Path == sample && e.Gap == "" && strings.TrimSpace(e.Before) == "blue" && strings.TrimSpace(e.After) == "green" {
			if err := run(exe, "diff", fmt.Sprint(e.ID)); err != nil {
				return err
			}
			fmt.Printf("Verified demo in %s. Run stepprint init in your project to record future edits.\n", time.Since(start).Round(time.Second))
			return nil
		}
	}
	return errors.New("edit succeeded but the diff is missing; review all StepPrint hooks before submitting the prompt")
}

func codexCLI() (string, error) {
	name := "codex"
	if runtime.GOOS == "windows" {
		name = "codex.exe"
	}
	path, err := exec.LookPath(name)
	if err == nil {
		return filepath.Abs(path)
	}
	if runtime.GOOS == "windows" {
		if launcher, err := exec.LookPath("codex.cmd"); err == nil {
			path := filepath.Join(filepath.Dir(launcher), "node_modules", "@openai", "codex", "node_modules", "@openai", "codex-win32-x64", "vendor", "x86_64-pc-windows-msvc", "bin", "codex.exe")
			if _, err := os.Stat(path); err == nil {
				return filepath.Abs(path)
			}
		}
	}
	return "", errors.New("install Codex CLI on PATH and retry")
}
