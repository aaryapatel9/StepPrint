# StepPrint

See the steps behind the diff. StepPrint records Codex CLI hooks locally.

## Try it in one repository

Install Git and Go 1.25+. Run `go test ./...` and `go build -o stepprint .`
(use `stepprint.exe` on Windows). Keep the binary at a stable trusted path.
Run `./stepprint hooks` and merge the JSON into the target repository's
`.codex/hooks.json`. Preserve existing hooks. Start Codex CLI in the trusted
repository and review the commands with `/hooks` before enabling them.
Remove the StepPrint entries to stop recording. Avoid registering them twice.

In a disposable repository ask Codex to change a text file with apply_patch.
Use the session ID from list, then the PostToolUse event ID from show.

```sh
stepprint list
stepprint show SESSION
stepprint diff EVENT
stepprint find --path sample.txt
stepprint purge SESSION
```

## Coverage

StepPrint records session boundaries, prompt submission times, tool calls,
permission requests and stops. For apply_patch it captures a redacted snapshot
per local path inside the working directory. A move has two paths. Snapshots
are paired by session, tool call ID and path. An unmatched pre-hook means
the outcome is unknown. A permission request alone says nothing about approval.

Shell commands may change files without individual edit hooks. Shell exit
status is reported when available as a numeric exit_code. Missing and empty
files look alike. Concurrent edits can affect snapshots. Hook delivery is
synchronous. Ingestion errors leave gaps and do not stop the agent.

## Local data

The SQLite database in ~/.stepprint (override with STEPPRINT_HOME) is sensitive.
Prompt and assistant message bodies are omitted. Commands, output and file
copies may contain secrets despite best-effort redaction. Place config.json
in the data directory to override defaults, for example
`{"Patterns":["CUSTOM_[A-Z]+"],"Days":30,"MaxMB":512}`.
SessionEnd checks age and logical payload size. Zero disables each limit.
Purging removes rows. SQLite may retain allocated space.

## Verification

`go test ./...` uses sample hook payloads and temporary files without a model
or account. On Windows a disposable Codex CLI session with scripted localhost
responses delivered lifecycle, shell, permission and pre-patch events. The
Windows sandbox prevented patch completion. Successful post-edit diffs have
been tested with fixtures only. See the [Codex hook reference](https://developers.openai.com/codex/hooks/).
