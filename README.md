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
status is reported when available as a numeric exit_code. Before and after hashes use SHA-256 over masked text. Missing and empty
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

Run `go test ./...` for sample payloads. For a live Windows integration test,
build `go build -o stepprint.exe .` and run `python scripts/codex_smoke.py`
from the repository root. This uses Python 3.10+, Git and codex.exe on PATH.
Tested with Codex CLI 0.180.0-alpha.5.1. The app-server protocol is experimental.

The test creates a disposable Git repository, Codex home and StepPrint store.
It trusts only the generated StepPrint hooks there. A scripted loopback provider
supplies one tool call and a final message without model credentials or credits.
Codex executes the patch. The test checks both files on disk and their recorded
diffs, then removes the temporary directory.

The test checks that Codex selected workspace-write with approvals set to never.
It fails on any approval request. On Windows, Python 3.13 creates private
temporary directories with an OWNER RIGHTS access rule. The restricted token
could not write to a repository inside that directory on the test machine.
The test keeps the profile and database private and creates a separate Git
working directory under the user's temp folder with inherited permissions.
It removes both directories on exit. No sandbox retry is approved.
The outer Bash call may lack a completion even when the inner patch succeeds.
Use the completed apply_patch IDs for diffs.

[Codex hooks](https://developers.openai.com/codex/hooks/)

The second session changes red to blue, runs a command that exits 1, and
restores red. It verifies both intermediate diffs and a clean Git tree.
Codex can omit the numeric exit code from the hook even when the app server
knows it. StepPrint displays `exit-unknown` for such shell completions.

### Privacy checks

Recording skips an event if a custom pattern is invalid. The ingest warning
omits the pattern and payload. Codex may hide hook stderr, so a skipped event
can leave a gap with no timeline entry. For delivered edits, show reports
snapshot exclusions such as sensitive paths, binary files and files over 1 MiB.
Redaction rules match the original text and overlapping matches are combined.

The Go CLI privacy test scans the local store and surviving temporary files
after each command. It cannot detect transient files deleted before inspection,
unrecognized secret formats or copies held by other applications.

## Recording health

Run `stepprint doctor` from your repo to check configuration, a rolled-back
SQLite write and the generated PreToolUse and PostToolUse command entries in
project or user hooks.json. Review trust with /hooks in Codex. Doctor cannot
verify actual delivery. A failed check exits nonzero.

Failed ingestion attempts replace last-ingest-warning.json in the data directory
with only UTC time and a fixed reason. Doctor shows this historical warning even
after recovery. It has no session identifier. A missing hook or inaccessible
data directory can leave no warning.

## Capture coverage

The local Codex smoke test counts expected pre/post file deliveries by path
and phase, including repeat edits. It requires all eight file hooks across
the two scenarios (a 95% threshold rounded up). Unmatched starts and unknown
exit codes are reported separately. This measures scripted patch coverage only.

A separate local fixture sends parallel hook processes for two files, then
withholds a completion and an entire edit. The test requires all three missing
deliveries to appear by path and phase. Only a known action list can reveal an
edit for which no hooks arrived.

## Event compatibility

[Event schema v1](docs/event-v1.schema.json) describes the JSON payload in
SQLite. SchemaVersion is separate from the adapter Version and SQLite user_version.
The row ID wins over the payload ID when reading. Unversioned events remain
readable as v0. Missing snapshot metadata stays unknown. Readers reject future
versions to prevent misleading reviews. A missing shell exit code stays
exit-unknown. The adapter fixtures in internal/codex/hooks.jsonl cover all
seven registered hooks and run with go test ./....

## Codex CLI compatibility

Run `stepprint doctor` to compare the CLI on PATH with the exact Windows
build verified above. A warning is advisory and does not block recording.
On Windows doctor checks codex.exe, which may differ from an npm wrapper.
After an upgrade, check `codex.exe --version`, rebuild StepPrint and run
`python -B scripts/codex_smoke.py` from the repo root. Both scripted sessions
and the fault fixture must pass before adding a build to the tested list.

## Manual cleanup

Run `stepprint cleanup --dry-run` to preview eligible sessions, then
`stepprint cleanup` to delete them. Each invocation uses the current config
and database, so new activity between commands can change the plan.
SessionEnd applies the same policy automatically. Interrupted sessions remain
eligible even if they never delivered SessionEnd.

Days expires sessions by their latest activity. MaxMB counts serialized
payloads in MiB, keeping the newest whole sessions by insertion order until
the first one would exceed the budget. That session and all older sessions
are removed. Active sessions can be removed, including the newest session
if it alone exceeds the limit. Preview first, preferably between recordings.
The totals measure logical payload bytes. SQLite can reuse pages without
returning disk space to Windows. Command detail keeps its 4096-byte cap
plus a truncation marker.
