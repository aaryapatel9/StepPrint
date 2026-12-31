"""Paired local timings for a fixed workload with and without StepPrint."""
import argparse
import contextlib
import json
import math
import os
from pathlib import Path
import sqlite3
import statistics
import subprocess
import sys
import tempfile
from time import perf_counter_ns


def measure(binary, directory, files, count):
    repo = directory / "repo"
    subprocess.run(["git", "init", "-q", repo], check=True)
    home = directory / "data"
    env = dict(os.environ, STEPPRINT_HOME=str(home))
    targets = [repo / f"file{i}.txt" for i in range(files)]
    content = b"x" * 4095 + b"\n"
    for path in targets:
        path.write_bytes(content)
    subprocess.run(["git", "add", "."], cwd=repo, check=True)
    subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=local@example.invalid",
                    "commit", "--allow-empty", "-qm", "fixture", "--no-gpg-sign"], cwd=repo, check=True)
    patch = "".join(f"*** Update File: {p.name}\n" for p in targets)
    shell = [sys.executable, "-I", "-S", "-c", "print('ok')"]
    tool = "apply_patch" if files else "Bash"
    args = {"patch": "*** Begin Patch\n" + patch + "*** End Patch"} if files else {"command": "python -c print('ok')"}

    def ingest(phase, call):
        payload = dict(session_id="bench", cwd=str(repo), hook_event_name=phase,
                       tool_name=tool, tool_use_id=str(call), tool_input=args)
        if phase == "PostToolUse" and not files:
            payload["tool_response"] = dict(exit_code=0, output="ok")
        proc = subprocess.run([binary, "ingest"], input=json.dumps(payload).encode(),
                              cwd=repo, env=env, capture_output=True, check=True)
        if proc.stderr:
            raise RuntimeError(proc.stderr)

    def action(enabled, call):
        for path in targets:
            path.write_bytes(content)
        start = perf_counter_ns()
        if enabled:
            ingest("PreToolUse", call)
        if files:
            for path in targets:
                path.write_bytes(b"y" + content[1:])
        else:
            subprocess.run(shell, cwd=repo, stdout=subprocess.DEVNULL, check=True)
        if enabled:
            ingest("PostToolUse", call)
        return (perf_counter_ns() - start) / 1e6

    def usage():
        db = home / "stepprint.db"

        with contextlib.closing(sqlite3.connect(db.as_uri() + "?mode=ro", uri=True)) as conn:
            rows, size = conn.execute("SELECT count(*),sum(length(payload)) FROM events").fetchone()
        return rows, size, db.stat().st_size

    action(False, -1)
    action(True, -1)
    initial, payload, disk = usage()
    samples = []
    for i in range(count):
        pair = {enabled: action(enabled, i) for enabled in (bool(i % 2), not bool(i % 2))}
        samples.append((pair[False], pair[True], pair[True] - pair[False]))
    rows, size, allocated = usage()
    expected = 2 * max(files, 1)
    if initial != expected or rows != expected * (count + 1):
        raise RuntimeError("Unexpected recorded event count")
    print(f"{files} files, {count} pairs, {rows-initial} events", flush=True)
    for label, values in zip(("disabled", "enabled", "added"), zip(*samples)):
        print(f"{label}: median {statistics.median(values):.2f} ms, p95 {sorted(values)[math.ceil(.95*count)-1]:.2f} ms")
    print(f"Bytes/action: payload {(size-payload)/count:.1f}, SQLite {(allocated-disk)/count:.1f}", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--samples", type=int, default=30)
    parser.add_argument("--binary", type=Path, default=Path("stepprint.exe"))
    options = parser.parse_args()
    if options.samples < 2:
        parser.error("use at least two samples")
    for files in (0, 1, 5):
        with tempfile.TemporaryDirectory() as directory:
            measure(options.binary.resolve(strict=True), Path(directory).resolve(), files, options.samples)
