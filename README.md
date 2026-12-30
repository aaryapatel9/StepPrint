# StepPrint

See the steps behind the diff. This early Go CLI records Claude Code hooks locally.

## Try it

With Go 1.25+ and Git installed, run `go test ./...` and `go build -o stepprint .`
(use `stepprint.exe` on Windows). Keep the binary at a stable, trusted path.
Run `./stepprint hooks` and merge the generated hooks into your personal
`~/.claude/settings.json`, preserving existing hooks. Restart Claude Code.
This enables recording across projects. Remove the StepPrint entries to stop.

In a disposable project ask Claude to write a file, edit it again, and run
a failing command. Then use the session and completed edit IDs printed below.

```sh
stepprint list
stepprint show SESSION
stepprint diff EVENT
stepprint find --path sample.txt
stepprint purge SESSION
```

## Privacy and coverage

The local SQLite database in ~/.stepprint (override with STEPPRINT_HOME)
holds sensitive data. Command lines, output and snapshots may include secrets
even after best-effort masking. Prompt and response bodies are omitted.
Use config.json there to override defaults, for example
`{"Patterns":["CUSTOM_[A-Z]+"],"Days":30,"MaxMB":512}`.
SessionEnd checks age and logical payload size. Zero disables each limit.
Purging removes session rows. Database files may retain allocated space.

StepPrint observes hook deliveries and cannot block actions or detect log
tampering. Failed ingestion returns success to Claude and can leave gaps.
Direct edits use bounded redacted file copies inside SQLite. Missing and
empty files look alike. Shell scripts, subprocesses and concurrent edits can
produce unobserved or misattributed changes. Review only trusted sessions.
Hooks run synchronously. Live agent compatibility is still being evaluated.

## Local Claude Code smoke test

Use Python 3.10+, Git, Claude Code and a local llama.cpp build with a
tool-capable GGUF model. From the repository root, run in separate terminals:

```sh
llama-server -m /path/to/model.gguf -a local --host 127.0.0.1 --port 18765 -c 16384 -np 1 --reasoning off --jinja --no-webui
python scripts/local_smoke.py ./stepprint.exe
```

Use ./stepprint on Unix. The script uses placeholder credentials and a
loopback endpoint. It generates temporary hook settings and a separate
database, permits Read and Edit, and checks both the resulting file and
the recorded diff. It removes the temporary repository on exit. Model
tool selection can vary. The CLI must be able to run Git Bash on Windows.
