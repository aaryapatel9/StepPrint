# Your first StepPrint change

A useful first contribution is a test for an edge case you have seen while reviewing an agent session. You can work entirely with invented data. No API keys or accounts are needed for the demo or Go tests.

## Set up locally

Install Git and Go 1.25 or newer. Python 3.10+ runs the optional demo. Fork the repo on GitHub if you plan to send a patch, and substitute your fork URL below.

```sh
git clone https://github.com/aaryapatel9/StepPrint.git
cd StepPrint
go mod download
go run . --help
go test ./...
python scripts/demo.py
```

Use python3 if needed. The demo mode builds a temporary executable, records two edits from sample data, prints both diffs and cleans up. It leaves your personal Codex setup alone. The first build downloads Go modules. An optional local Dev Container provides Go and Python. Review its configuration before opening.

## Pick a task

Browse [good first issues](https://github.com/aaryapatel9/StepPrint/labels/good%20first%20issue). Read the comments and check for a linked PR. Comment `/assign` on an unassigned help wanted issue to claim it. Please take one at a time. If you need to step away, leave a handoff and ask the maintainer to free the task. For larger changes, use [Discussions](https://github.com/aaryapatel9/StepPrint/discussions) to agree on the behavior first.

| If you're interested in | Start here | Focused check |
| --- | --- | --- |
| How a Codex patch becomes an event | internal/codex/parse.go | `go test ./internal/codex` |
| File exclusions and redaction | internal/privacy/privacy.go | `go test ./internal/privacy` |
| Pairing snapshots and purging records | internal/store/store.go | `go test ./internal/store` |
| CLI commands and diffs | main.go | `go test .` |

## Send a pull request

Create a branch with `git switch -c fix/short-description`. Reproduce the problem with a small fixture, make the change, and run the focused check. Use fake paths and invented credentials. Never attach a real session database. Follow [SECURITY.md](SECURITY.md) if you found a leak.

```sh
go fmt ./...
go test ./...
go vet ./...
git diff --check
```

Inspect the diff, stage only relevant files and push to your fork. Open a PR against main with a short explanation, a linked issue and the checks you ran. Tell reviewers about any untested platforms. Reviewers check privacy before persistence, compatibility with previous sessions and behavior when hooks are missing. CI exercises packaged binaries using local scripted responses.

## AI assistance

AI tools are allowed. Explain what they helped with and how you verified the result. You must be able to explain every line you submit. Never send private hook payloads or credentials to a model. Verify citations and dependencies yourself.

## Review and recognition

Thank reviewers by following up on feedback and sharing a minimal reproduction. Credit collaborators in the PR with their permission. See [governance](GOVERNANCE.md) for how to become a maintainer and our [code of conduct](CODE_OF_CONDUCT.md) for community expectations.
