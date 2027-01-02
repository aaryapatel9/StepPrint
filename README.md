# StepPrint

See the steps behind the diff. StepPrint records Codex CLI hooks locally.

[Demo walkthrough](https://github.com/aaryapatel9/StepPrint#run-the-demo-without-api-keys) · [Releases](https://github.com/aaryapatel9/StepPrint/releases) · [Contributing](CONTRIBUTING.md) · [Discussions](https://github.com/aaryapatel9/StepPrint/discussions)

## First diff in a disposable project

Use Git and Codex CLI on PATH. StepPrint supplies one scripted edit over
localhost. You do not need a model account, Go, Python or a paid provider.
The demo receives a fixed tool call on its first request regardless of the
prompt. Use only the sample prompt. Review executable paths before trusting hooks.

### Windows x64 (PowerShell)

Download the candidate into a fresh folder. Compare the SHA-256 hash with
the value in the release listing. The script also checks the published sidecar.
For independent build verification, follow the provenance instructions below.
The executable has no Authenticode signature. Stop if a security prompt is unclear.

```powershell
$ErrorActionPreference = 'Stop'
$tag = 'v1.0.0-rc.2'
$base = 'https://github.com/aaryapatel9/StepPrint/releases/download/' + $tag
$file = "stepprint-$tag-windows-amd64.zip"
$folder = Join-Path $env:LOCALAPPDATA ("StepPrint-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $folder | Out-Null
Set-Location $folder
curl.exe -fsSL "$base/$file" -o $file
if ($LASTEXITCODE) { throw 'Download failed' }
curl.exe -fsSL "$base/$file.sha256" -o "$file.sha256"
if ($LASTEXITCODE) { throw 'Checksum download failed' }
$hash = (Get-FileHash $file -Algorithm SHA256).Hash
if ($hash -ne ((Get-Content "$file.sha256" -Raw) -split '\s+')[0]) { throw 'Checksum mismatch' }
$hash
Expand-Archive $file -DestinationPath .\bin
.\bin\stepprint.exe quickstart
```

### Linux x64 and macOS ARM64

Download the native tar.gz and matching .sha256 from the
[candidate](https://github.com/aaryapatel9/StepPrint/releases/tag/v1.0.0-rc.2). Verify them as described below,
extract into a stable directory and run `./stepprint quickstart` there.

### Review, edit and exit

1. Check the disposable demo folder and the exact ingest command printed
   before Codex opens. Review the seven project hooks with /hooks. Only
   trust the commands matching that executable. Decline unexpected requests.
2. Check /status for stepprint_local and model local. Exit if prompted for
   login or if another provider is selected.
3. Submit `Change blue to green in sample.txt using apply_patch.` once.
   Approve only the sample.txt change if asked. Decline any sandbox escape.
4. Type /exit. StepPrint prints the diff with -blue and +green, then removes
   the demo directory, local profile and store. A forced process kill can
   leave temporary files behind. Use init separately for real projects.

## See an edit that Git no longer shows

An agent changes red to blue, then changes it back. The final file matches its
starting point. StepPrint lets you review the two edits separately.

![Two StepPrint diffs showing red becoming blue and returning to red](docs/demo.svg)

### Run the demo without API keys

With Git, Go 1.25+ and Python 3.10+, run this from a fresh checkout.
The demo uses synthetic hooks and a temporary store. No Codex login or
environment variables are required.

```sh
git clone https://github.com/aaryapatel9/StepPrint.git
cd StepPrint
python scripts/demo.py
```

## Contributing

Pick a [good first issue](https://github.com/aaryapatel9/StepPrint/labels/good%20first%20issue)
or [help measure performance on Linux or macOS](https://github.com/aaryapatel9/StepPrint/issues/22).
The [contributing guide](CONTRIBUTING.md) maps each package to a focused test.
Ask questions in [Discussions](https://github.com/aaryapatel9/StepPrint/discussions).
Report sensitive findings [privately](SECURITY.md).

Thanks to [everyone who contributed](https://github.com/aaryapatel9/StepPrint/graphs/contributors)
and the people who reproduce recording gaps with safe examples.

## Try it in one repository

Install Git and Go 1.25+. Run `go test ./...` and `go build -o stepprint .`
(use `stepprint.exe` on Windows). Keep the binary at a stable trusted path.
From the project root, preview with `stepprint init --dry-run` and install
with `stepprint init`. Run `stepprint doctor`, then review the commands
with `/hooks` in Codex before enabling them. Keep the binary at the same
location. The generated project commands include its absolute path. Review
the file before sharing it. Existing hooks are preserved and repeated setup
at the same path adds no duplicates.

Use `stepprint uninstall --dry-run` and `stepprint uninstall` from that repo
before moving the executable. This removes matching commands for that binary
and preserves local session history. An empty hooks object can remain.
Setup accepts strict JSON and reformats the file when changes are needed.
For manual setup, `stepprint hooks` still prints the hook configuration.

### Free test packages

On a passing pull request, download the artifact for your OS and architecture
from the Portability workflow. Unpack the outer GitHub artifact. Check the
inner archive against its .sha256 file using Get-FileHash on Windows,
sha256sum -c on Linux or shasum -a 256 -c on macOS. Extract the verified
archive to a stable location on PATH. CI artifacts expire after seven days.
The integration test times automated setup through a reviewed diff. It excludes
download, prerequisites and the time a person takes to review hook trust.

In a disposable repository ask Codex to change a text file with apply_patch.
Use the session ID from list, then the PostToolUse event ID from show.

```sh
stepprint list
stepprint show SESSION
stepprint diff EVENT
stepprint find --path sample.txt
stepprint purge SESSION
```

### Investigate a file by name

If you know the file name but not the session, start with `find`. The example
below is illustrative (synthetic data, not a real session). Check the actual
flags with `go run . find --help` and `go run . diff --help`.

```sh
$ stepprint find --path /tmp/demo/sample.txt
4 2026-01-02T10:00:00Z demo PreToolUse apply_patch pending /tmp/demo/sample.txt "Update sample.txt"
5 2026-01-02T10:00:00Z demo PostToolUse apply_patch completed /tmp/demo/sample.txt "Update sample.txt"
$ stepprint diff 5
Edited sample.txt
--- before/sample.txt
+++ after/sample.txt
@@ -1 +1 @@
-blue
+green
```

The same event ID (`5`) appears in both commands: `find` locates the completed
`PostToolUse` edit, and `diff` shows that event's before/after snapshot. An
incomplete edit is one StepPrint cannot pair into a known before/after state
(for example, a `PreToolUse` with no matching `PostToolUse`, or a gap such as
`No matching PreToolUse.`). In that case the outcome is unknown, so there is no
reliable diff to review. Keep session data private; use only synthetic examples
when sharing.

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

Run `go test ./...` for sample payloads. For a live integration test,
build `go build -o stepprint.exe .` on Windows or `go build -o stepprint .` on Linux/macOS and run `python scripts/codex_smoke.py`
from the repository root. This uses Python 3.10+, Git and the native Codex CLI on PATH.
Tested on Linux, macOS and Windows with Codex CLI 0.180.0. Windows also passed with 0.180.0-alpha.5.1. The app-server protocol is experimental.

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

Run `stepprint doctor` to compare the CLI on PATH with the exact
builds verified above. A warning is advisory and does not block recording.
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

## Crash recovery and hook timing

Each hook delivery commits all its paths in one SQLite transaction. If
recording stops between deliveries, the timeline can still show unmatched
starts. The recorder cannot recover events it never received or undo file
changes. The process-kill test checks SQLite integrity, prior snapshots,
rollback after the first insert and resumed pairing. It does not simulate
power loss. Run `go test ./internal/store -run TestCrashRecovery -count=5`.

Build the CLI and run `python -B scripts/bench_hooks.py --samples 30`
(use `--binary ./stepprint` on Unix). Each disposable Git repo gets one warmup
pair. Timed pairs alternate order with recording off and on. Each enabled
action includes two fresh ingest processes, JSON preparation, Git metadata,
masking and SQLite writes. The harness checks event counts. It excludes Codex
startup, hook dispatch, network and model time. Edits overwrite 4 KiB files
directly using synthetic patch headers. The shell fixture launches local
Python to print ok. Added latency is calculated per pair before summarizing.

Windows local baseline, 30 pairs per workload. Times are median / nearest-rank
p95 in milliseconds. Storage is mean growth per action after warmup.

| Action | Off | On | Added | Payload bytes | SQLite file bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| Shell | 28.93 / 32.65 | 358.23 / 397.26 | 333.66 / 366.25 | 1053 | 1229 |
| One file | 0.44 / 0.57 | 367.48 / 401.62 | 366.99 / 401.44 | 13557 | 14336 |
| Five files | 0.81 / 2.31 | 285.26 / 406.74 | 284.42 / 405.87 | 67786 | 71134 |

Use 450 ms added p95 per pair as a provisional regression threshold on this
machine. Remeasure before comparing machines. The five-file median was lower
in this run. The scenarios run sequentially and cache state can vary.

### Git metadata optimization

Run `python -B scripts/bench_hooks.py --baseline PATH_TO_OLD_BINARY --samples 30`
with the new binary in the default location or supplied via `--binary`.
This mode alternates old and new recording in the same working tree with
separate stores. Both recorders are enabled. Times include the fixture action
and two hook processes. The Git microbenchmark rotates query order and verifies
that the combined command matches the original outputs in the fixture.

Windows, Git 2.49.0.windows.1, baseline 3f572a3, 30 measured pairs per workload.
Median / nearest-rank p95 in ms, excluding warmup.

| Action | Before | After | Median reduction |
| --- | ---: | ---: | ---: |
| Shell | 243.76 / 258.70 | 132.04 / 147.85 | 46% |
| One file | 240.79 / 251.93 | 121.13 / 128.61 | 50% |
| Five files | 258.38 / 276.58 | 145.87 / 154.46 | 44% |

In the disposable repo the individual median times for root, commit and
branch were 21.41, 21.83 and 22.14 ms. The combined query took 22.85 ms.
Each hook still queries Git afresh. New repos without a first commit use
the separate queries as a fallback. These figures measure one Windows host.

## Release candidates

Install Git and Codex CLI first. Download the archive matching your OS and
CPU and its matching .sha256 file from [Releases](https://github.com/aaryapatel9/StepPrint/releases).
In the download directory compare the checksum using `sha256sum -c ARCHIVE.sha256`
on Linux, `shasum -a 256 -c ARCHIVE.sha256` on macOS or
`Get-FileHash ARCHIVE -Algorithm SHA256` on Windows. Replace ARCHIVE with the actual
filename. Verify the GitHub build identity before extracting:

```sh
gh attestation verify ARCHIVE --repo aaryapatel9/StepPrint --signer-workflow aaryapatel9/StepPrint/.github/workflows/release.yml
```

Check that the source tag in the attestation matches the candidate. Extract
to a stable location on PATH. GitHub provenance verifies the build origin.
The candidate lacks Windows Authenticode and macOS notarization.

### Verify an installation from the published RC

The Candidate installation workflow runs on standard public Windows, macOS
and Linux runners when its workflow or verification script changes. It uses
GitHub CLI to download the native v1.0.0-rc.1 archive, check the digest and
verify provenance against the release workflow and source tag. The tests use
the unpacked executable on PATH in a directory containing spaces. No checkout
build substitutes for a missing release asset.

The five-minute automated check starts before download and ends at the first
diff. Git, Python, GitHub CLI and Codex are
already on PATH. The disposable profile trusts only the generated hooks.
This timing excludes human review of hook trust, OS security prompts and
prerequisite installation. A first-time user walkthrough remains a release gate.

To reproduce locally, set GITHUB_REPOSITORY to aaryapatel9/StepPrint, authenticate
GitHub CLI for public release and attestation reads, and run
`python -B scripts/verify_install.py` with Python 3.13. The scripted model
uses localhost. The benchmark runs 30 pairs per workload and reports median
and p95 added time in milliseconds along with payload and database growth.

## Contributors

Thank you to everyone who has contributed code, tests, docs, and feedback to StepPrint!

<a href="https://github.com/aaryapatel9/StepPrint/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=aaryapatel9/StepPrint&max=100&v=7" alt="StepPrint contributors" />
</a>
