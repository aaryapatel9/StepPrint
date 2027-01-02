<div align="center">
  <img src="docs/stepprint-logo.svg" alt="StepPrint" width="420">

  <p><strong>See the steps behind the diff.</strong> StepPrint is a local-first flight recorder for <strong>Codex CLI</strong> that captures tool calls and per-file snapshots in SQLite — so you can review intermediate edits even after Git loses them.</p>

  <p>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache--2.0-blue.svg" alt="License: Apache-2.0"></a>
    <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.25+"></a>
    <a href="https://github.com/aaryapatel9/StepPrint/releases"><img src="https://img.shields.io/github/v/release/aaryapatel9/StepPrint?include_prereleases&amp;label=release" alt="Release"></a>
    <a href="https://buymeacoffee.com/aarya.patel"><img src="https://img.shields.io/badge/Buy%20Me%20a%20Coffee-support-FFDD00?logo=buymeacoffee&amp;logoColor=black" alt="Buy Me a Coffee"></a>
  </p>

  <p><a href="https://github.com/aaryapatel9/StepPrint#run-the-demo-without-api-keys">Demo walkthrough</a> · <a href="#first-diff-in-a-disposable-project">Quickstart</a> · <a href="https://github.com/aaryapatel9/StepPrint/releases">Releases</a> · <a href="#contributing">Contributing</a> · <a href="https://github.com/aaryapatel9/StepPrint/discussions">Discussions</a></p>
</div>

---

## See an edit that Git no longer shows

An agent changes `red` to `blue`, then changes it back. The final file matches its starting point. StepPrint lets you review the two edits separately.

![Two StepPrint diffs showing red becoming blue and returning to red](docs/demo.svg)

### Run the demo without API keys

With Git, Go 1.25+, and Python 3.10+, run this from a fresh checkout. The demo uses synthetic hooks and a temporary store — no Codex login or environment variables required.

```sh
git clone https://github.com/aaryapatel9/StepPrint.git
cd StepPrint
python scripts/demo.py
```

---

## First diff in a disposable project

Use Git and Codex CLI on `PATH`. `stepprint quickstart` supplies one scripted edit over `localhost` — no model account, Go, Python, or paid provider needed.

> The demo receives a fixed tool call on its first request regardless of the prompt. Use only the sample prompt and review executable paths before trusting hooks.

<details>
<summary><b>Windows x64 (PowerShell)</b></summary>

Download the candidate into a fresh folder. Compare the SHA-256 hash with the value in the release listing. The script also checks the published sidecar. For independent build verification, follow the provenance instructions below. The executable has no Authenticode signature — stop if a security prompt is unclear.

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

</details>

**Linux x64 & macOS ARM64:** Download the native `.tar.gz` and matching `.sha256` from the [v1.0.0-rc.2 release](https://github.com/aaryapatel9/StepPrint/releases/tag/v1.0.0-rc.2), verify them as described [below](#release-candidates), extract to a stable directory, and run `./stepprint quickstart`.

### Review, edit, and exit

1. Check the disposable demo folder and the exact ingest command printed before Codex opens. Review the seven project hooks with `/hooks`. Only trust the commands matching that executable; decline unexpected requests.
2. Check `/status` for `stepprint_local` and model `local`. Exit if prompted for login or if another provider is selected.
3. Submit `Change blue to green in sample.txt using apply_patch.` once. Approve only the `sample.txt` change if asked. Decline any sandbox escape.
4. Type `/exit`. StepPrint prints the diff with `-blue` and `+green`, then removes the demo directory, local profile, and store. (A forced process kill can leave temporary files behind. Use `init` separately for real projects.)

---

## Try it in one repository

Install Git and Go 1.25+, then build and keep the binary at a stable trusted path:

```sh
go test ./...
go build -o stepprint .   # use stepprint.exe on Windows
```

From your project root:

```sh
stepprint init --dry-run   # preview hook changes
stepprint init             # install project hooks
stepprint doctor           # verify config, SQLite, and hook entries
```

Review the commands with `/hooks` in Codex before enabling them. The generated project commands include the binary's absolute path — review `.codex/hooks.json` before sharing it. Existing hooks are preserved and repeated setup adds no duplicates.

Use `stepprint uninstall --dry-run` and `stepprint uninstall` before moving the executable. This removes matching commands for that binary while preserving local session history (an empty `hooks` object can remain). Setup accepts strict JSON and reformats the file when changes are needed. For manual setup, `stepprint hooks` prints the hook configuration.

### Everyday commands

In a disposable repository, ask Codex to change a text file with `apply_patch`. Use the session ID from `list`, then the `PostToolUse` event ID from `show`:

```sh
stepprint list
stepprint show SESSION
stepprint diff EVENT
stepprint find --path sample.txt
stepprint purge SESSION
```

### Investigate a file by name

If you know the file name but not the session, start with `find`. The example below is illustrative (synthetic data, not a real session). Check the actual flags with `go run . find --help` and `go run . diff --help`.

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

The same event ID (`5`) appears in both commands: `find` locates the completed `PostToolUse` edit, and `diff` shows that event's before/after snapshot. An incomplete edit is one StepPrint cannot pair into a known before/after state (for example, a `PreToolUse` with no matching `PostToolUse`, or a gap such as `No matching PreToolUse.`). In that case the outcome is unknown, so there is no reliable diff to review. Keep session data private; use only synthetic examples when sharing.

In PowerShell, quote the path so the space in `demo notes` stays within one argument.

```powershell
stepprint find --path '.\demo notes\color.txt'
```

Illustrative output from `find`:

```text
1 2026-01-02T10:00:00Z demo PreToolUse apply_patch pending C:\demo\demo notes\color.txt ""
2 2026-01-02T10:00:01Z demo PostToolUse apply_patch completed C:\demo\demo notes\color.txt ""
```

A pending `PreToolUse` event may lack an after snapshot if StepPrint never receives the matching `PostToolUse` hook. Use the completed edit's ID (`2` here) to see its diff.

```powershell
stepprint diff 2
```

---

## Coverage & local data

- **What's recorded:** session boundaries, prompt submission times, tool calls, permission requests, and stops. For `apply_patch`, StepPrint captures a redacted snapshot per local path inside the working directory (a move has two paths), paired by session, tool call ID, and path.
- **Honest gaps:** an unmatched pre-hook means the outcome is unknown. A permission request alone says nothing about approval. Shell commands may change files without individual edit hooks; shell exit status is reported when available as a numeric `exit_code` (otherwise `exit-unknown`). Before and after hashes use SHA-256 over masked text; missing and empty files look alike. Concurrent edits can affect snapshots. Hook delivery is synchronous, and ingestion errors leave gaps without stopping the agent.
- **Local storage:** the SQLite database in `~/.stepprint` (override with `STEPPRINT_HOME`) is sensitive. Prompt and assistant message bodies are omitted, but commands, output, and file copies may contain secrets despite best-effort redaction.
- **Configuration (`config.json`):** place in the data directory to override defaults, e.g. `{"Patterns":["CUSTOM_[A-Z]+"],"Days":30,"MaxMB":512}`. `SessionEnd` checks age and logical payload size (`0` disables each limit). Purging removes rows; SQLite may retain allocated space.

---

## Details & verification

<details>
<summary><b>Verification & live Codex smoke test</b></summary>

Run `go test ./...` for sample payloads. For a live integration test, build `go build -o stepprint.exe .` on Windows or `go build -o stepprint .` on Linux/macOS and run `python scripts/codex_smoke.py` from the repository root (requires Python 3.10+, Git, and native Codex CLI on `PATH`).

Tested on Linux, macOS, and Windows with Codex CLI `0.180.0`. Windows also passed with `0.180.0-alpha.5.1`. The app-server protocol is experimental.

The test creates a disposable Git repository, Codex home, and StepPrint store, trusting only the generated StepPrint hooks. A scripted loopback provider supplies one tool call and a final message without model credentials or credits. Codex executes the patch, and the test checks both files on disk and their recorded diffs before cleaning up.

It verifies that Codex selected `workspace-write` with approvals set to `never`, and fails on any approval request. On Windows, Python 3.13 creates private temporary directories with an `OWNER RIGHTS` access rule that blocks the restricted token, so the test keeps the profile/database private and places the disposable Git working directory under the user's temp folder with inherited permissions, removing both on exit. The outer Bash call may lack a completion even when the inner patch succeeds — use the completed `apply_patch` IDs for diffs. See [Codex hooks](https://developers.openai.com/codex/hooks/).

The second session changes `red` to `blue`, runs a command that exits `1`, and restores `red`, verifying both intermediate diffs and a clean Git tree. Codex can omit the numeric exit code from the hook even when the app server knows it; StepPrint displays `exit-unknown` for such shell completions.

</details>

<details>
<summary><b>Privacy checks, recording health & capture coverage</b></summary>

- **Privacy checks:** Recording skips an event if a custom pattern is invalid, and the ingest warning omits the pattern and payload. Codex may hide hook stderr, so a skipped event can leave a gap with no timeline entry. For delivered edits, `show` reports snapshot exclusions such as sensitive paths, binary files, and files over 1 MiB. Redaction rules match the original text and overlapping matches are combined. The Go CLI privacy test scans the local store and surviving temporary files after each command; it cannot detect transient files deleted before inspection, unrecognized secret formats, or copies held by other applications.
- **Recording health:** Run `stepprint doctor` from your repo to check configuration, a rolled-back SQLite write, and the generated `PreToolUse` and `PostToolUse` command entries in project or user `hooks.json`. Review trust with `/hooks` in Codex. Doctor cannot verify actual delivery; a failed check exits nonzero. Failed ingestion attempts replace `last-ingest-warning.json` in the data directory with only UTC time and a fixed reason (no session ID), shown by `doctor` even after recovery.
- **Capture coverage:** The local Codex smoke test counts expected pre/post file deliveries by path and phase (including repeat edits) and requires all 8 file hooks across both scenarios (a 95% threshold rounded up). A separate fixture sends parallel hook processes for two files, then withholds a completion and an entire edit, requiring all three missing deliveries to appear by path and phase.

</details>

<details>
<summary><b>Event & Codex CLI compatibility</b></summary>

- **Event schema:** [Event schema v1](docs/event-v1.schema.json) describes the JSON payload in SQLite. `SchemaVersion` is separate from the adapter `Version` and SQLite `user_version`. The row ID wins over the payload ID when reading. Unversioned events remain readable as v0, missing snapshot metadata stays unknown, and readers reject future versions. A missing shell exit code stays `exit-unknown`. The fixtures in `internal/codex/hooks.jsonl` cover all seven registered hooks and run with `go test ./...`.
- **Codex CLI compatibility:** `stepprint doctor` compares the CLI on `PATH` with the verified builds above (warnings are advisory and do not block recording). On Windows, `doctor` checks `codex.exe`, which may differ from an npm wrapper. After an upgrade, check `codex.exe --version`, rebuild StepPrint, and run `python -B scripts/codex_smoke.py` from the repo root.

</details>

<details>
<summary><b>Manual cleanup</b></summary>

Run `stepprint cleanup --dry-run` to preview eligible sessions, then `stepprint cleanup` to delete them. Each invocation uses the current config and database, so new activity between commands can change the plan. `SessionEnd` applies the same policy automatically, and interrupted sessions remain eligible even if they never delivered `SessionEnd`.

`Days` expires sessions by their latest activity. `MaxMB` counts serialized payloads in MiB, keeping the newest whole sessions by insertion order until the first one would exceed the budget; that session and all older sessions are removed. Active sessions can be removed, including the newest session if it alone exceeds the limit. Preview first, preferably between recordings. SQLite may reuse pages without returning disk space to Windows. Command detail keeps its 4096-byte cap plus a truncation marker.

</details>

<details>
<summary><b>Crash recovery & hook timing benchmarks</b></summary>

Each hook delivery commits all its paths in one SQLite transaction. If recording stops between deliveries, the timeline can still show unmatched starts. The process-kill test checks SQLite integrity, prior snapshots, rollback after the first insert, and resumed pairing (it does not simulate power loss). Run `go test ./internal/store -run TestCrashRecovery -count=5`.

Build the CLI and run `python -B scripts/bench_hooks.py --samples 30` (use `--binary ./stepprint` on Unix). Each disposable Git repo gets one warmup pair; timed pairs alternate recording off and on. Each enabled action includes two fresh ingest processes, JSON preparation, Git metadata, masking, and SQLite writes (excluding Codex startup, hook dispatch, network, and model time).

**Windows local baseline (30 pairs/workload, median / nearest-rank p95 in ms):**

| Action | Off | On | Added | Payload bytes | SQLite file bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| Shell | 28.93 / 32.65 | 358.23 / 397.26 | 333.66 / 366.25 | 1053 | 1229 |
| One file | 0.44 / 0.57 | 367.48 / 401.62 | 366.99 / 401.44 | 13557 | 14336 |
| Five files | 0.81 / 2.31 | 285.26 / 406.74 | 284.42 / 405.87 | 67786 | 71134 |

Use 450 ms added p95 per pair as a provisional regression threshold on this machine. Remeasure before comparing machines.

**Git metadata optimization** (`python -B scripts/bench_hooks.py --baseline PATH_TO_OLD_BINARY --samples 30`, Windows, Git `2.49.0.windows.1`, baseline `3f572a3`):

| Action | Before | After | Median reduction |
| --- | ---: | ---: | ---: |
| Shell | 243.76 / 258.70 | 132.04 / 147.85 | 46% |
| One file | 240.79 / 251.93 | 121.13 / 128.61 | 50% |
| Five files | 258.38 / 276.58 | 145.87 / 154.46 | 44% |

Individual median times for root, commit, and branch were 21.41, 21.83, and 22.14 ms; the combined query took 22.85 ms. New repos without a first commit use separate queries as a fallback.

</details>

<details>
<summary><b>Release candidates & provenance verification</b></summary>

Install Git and Codex CLI first. Download the archive matching your OS/CPU and its `.sha256` sidecar from [Releases](https://github.com/aaryapatel9/StepPrint/releases). Verify the checksum with `sha256sum -c ARCHIVE.sha256` (Linux), `shasum -a 256 -c ARCHIVE.sha256` (macOS), or `Get-FileHash ARCHIVE -Algorithm SHA256` (Windows), then verify GitHub build provenance before extracting:

```sh
gh attestation verify ARCHIVE --repo aaryapatel9/StepPrint --signer-workflow aaryapatel9/StepPrint/.github/workflows/release.yml
```

Check that the source tag in the attestation matches the candidate and extract to a stable location on `PATH`. The candidate lacks Windows Authenticode and macOS notarization.

**Free PR test packages:** On a passing pull request, download the artifact for your OS/arch from the `Portability` workflow, unpack the outer artifact, verify the inner archive against its `.sha256` file, and extract to a stable location on `PATH`. CI artifacts expire after 7 days.

**Candidate installation workflow:** Runs on public Windows, macOS, and Linux runners when its workflow or verification script changes. It downloads the native RC2 archive on PRs or the selected tag on manual runs, verifies digest and provenance, and runs `quickstart`, `codex_smoke.py` and `bench_hooks.py`. To reproduce locally, set `GITHUB_REPOSITORY=aaryapatel9/StepPrint`, authenticate `gh`, and run `python -B scripts/verify_install.py` with Python 3.13.

</details>

---

## Contributing

We'd love your help! To get started:

1. Pick a [good first issue](https://github.com/aaryapatel9/StepPrint/labels/good%20first%20issue), browse [help wanted](https://github.com/aaryapatel9/StepPrint/labels/help%20wanted), or [measure hook latency on Linux/macOS](https://github.com/aaryapatel9/StepPrint/issues/22).
2. Comment `/assign` on any issue to claim it.
3. Read [CONTRIBUTING.md](CONTRIBUTING.md) for package maps and focused test commands.

Ask questions in [Discussions](https://github.com/aaryapatel9/StepPrint/discussions) and report sensitive findings [privately](SECURITY.md).

## Contributors

Thank you to everyone who has contributed to StepPrint!

<a href="https://github.com/aaryapatel9/StepPrint/graphs/contributors">
  <img src="docs/contributors.svg" alt="StepPrint contributors" />
</a>

## License

StepPrint is licensed under the [Apache License 2.0](LICENSE).
