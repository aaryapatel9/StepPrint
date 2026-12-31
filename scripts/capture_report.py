"""Audit StepPrint's disposable fixture database against independently scheduled edits."""

from collections import Counter
from contextlib import closing
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import sqlite3
import subprocess


def events(env, session):
    path = Path(env["STEPPRINT_HOME"]) / "stepprint.db"
    with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
        rows = db.execute("SELECT payload FROM events WHERE session=? ORDER BY id", (session,))
        return [json.loads(payload) for (payload,) in rows]


def audit(rows, expected):
    # Preserve multiplicity: two separate edits can target the same file.
    observed = Counter((e["Hook"], Path(e["Path"]).name) for e in rows
                       if e["Tool"] == "apply_patch" and not e["Gap"])
    missing = Counter(expected) - observed
    pending = Counter()
    unknown = []
    for e in rows:
        key = (e["CallID"], e["Tool"], e["Path"])
        if e["Hook"] == "PreToolUse":
            pending[key] += 1
        elif e["Hook"] == "PostToolUse":
            if pending[key]:
                pending[key] -= 1
            if e["Status"] == "exit-unknown":
                unknown.append(e["CallID"])
    return missing, list(pending.elements()), unknown


def check_live(env, session, reversal):
    names = ["sample.txt", "sample.txt" if reversal else "second.txt"]
    expected = [(hook, name) for name in names for hook in ("PreToolUse", "PostToolUse")]
    rows = events(env, session)
    missing, pending, unknown = audit(rows, expected)
    captured = len(expected) - sum(missing.values())
    print(f"Live file hooks: {captured}/{len(expected)}. Missing: {dict(missing)}")
    print("Unmatched starts:", pending, "Unknown exit codes:", unknown)
    if captured / len(expected) < .95 or missing:
        raise RuntimeError("Missing live file hooks")


def fault_cases(exe, env, repo):
    session = "fault-fixture"

    def deliver(call, name, phase):
        event = dict(session_id=session, cwd=str(repo), hook_event_name=phase,
                     tool_name="apply_patch", tool_use_id=call,
                     tool_input=dict(command=f"*** Update File: {name}"))
        subprocess.run([exe, "ingest"], input=json.dumps(event), env=env, text=True, check=True)

    pre, post = "PreToolUse", "PostToolUse"
    paths = ["one.txt", "two.txt"]
    for name in paths:
        (repo / name).write_bytes(b"start\n")
    with ThreadPoolExecutor(max_workers=2) as pool:
        for phase in [pre, post]:
            if phase == post:
                for name in paths:
                    (repo / name).write_bytes(name.encode())
            list(pool.map(lambda name: deliver(name, name, phase), paths))
    baseline = events(env, session)
    if len(baseline) != 4:
        raise RuntimeError("Concurrent delivery lost events")
    for e in baseline:
        if e["Hook"] == post and (e["Before"] != "start\n" or e["After"] != Path(e["Path"]).name):
            raise RuntimeError("Concurrent snapshots paired incorrectly")

    # Interrupt one call and drop both deliveries for a second planned edit.
    deliver("interrupted", "one.txt", pre)
    expected = [(phase, name) for name in paths + ["one.txt", "missing.txt"] for phase in [pre, post]]
    missing, pending, unknown = audit(events(env, session), expected)
    print("Injected missing hooks:", dict(missing), "Unfinished calls:", pending)
    if (missing != Counter([(post, "one.txt"), (pre, "missing.txt"), (post, "missing.txt")])
            or len(pending) != 1 or pending[0][0] != "interrupted" or unknown):
        raise RuntimeError("Coverage report missed an injected gap")
    timeline = subprocess.check_output([exe, "show", session], env=env, text=True)
    if "Outcome unknown" not in timeline:
        raise RuntimeError("Interrupted action missing from timeline")
