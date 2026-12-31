package main

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const testedStable = "0.180.0"
const testedCLI = "0.180.0-alpha.5.1"

func compatibility(output, platform string) string {
	fields := strings.Fields(output)
	tested := "tested on Windows, Linux and macOS: " + testedStable + "; Windows also: " + testedCLI
	if len(fields) != 2 || fields[0] != "codex-cli" || strings.IndexFunc(fields[1], func(r rune) bool {
		return !strings.ContainsRune("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ.-+", r)
	}) >= 0 {
		return "WARN Codex version unavailable (" + tested + ")"
	}
	if fields[1] == testedStable && (platform == "linux" || platform == "darwin" || platform == "windows") {
		return fmt.Sprintf("OK Codex CLI %s (tested on %s)", testedStable, platform)
	}
	if platform == "windows" && fields[1] == testedCLI {
		return "OK Codex CLI " + testedCLI + " (tested on Windows)"
	}
	return fmt.Sprintf("WARN Codex CLI %s on %s is untested (%s)", fields[1], platform, tested)
}

func reportCLI() {
	name := "codex"
	if runtime.GOOS == "windows" {
		name = "codex.exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, name, "--version").Output()
	if err != nil {
		output = nil
	}
	fmt.Println(compatibility(string(output), runtime.GOOS))
}
