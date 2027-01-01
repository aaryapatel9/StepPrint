"""Record two synthetic edits and show the diff that vanished from Git."""
import json
import os
from pathlib import Path
import subprocess
import tempfile


def demo():
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp).resolve()
        exe = root / ("stepprint.exe" if os.name == "nt" else "stepprint")
        subprocess.run(["go", "build", "-o", exe, "."], check=True)
        repo = root / "example"
        repo.mkdir()
        env = dict(os.environ, STEPPRINT_HOME=str(root / "store"))

        def run(*args, payload=None):
            return subprocess.check_output([exe, *args], cwd=repo, env=env,
                                           input=payload, text=True).strip()

        sample = repo / "color.txt"
        sample.write_text("red\n")
        for number, color in enumerate(["blue", "red"]):
            hook = dict(session_id="demo", tool_name="apply_patch", tool_use_id=str(number),
                        cwd=str(repo), tool_input={"patch": "*** Update File: color.txt"})
            for phase in ("PreToolUse", "PostToolUse"):
                if phase == "PostToolUse":
                    sample.write_text(color + "\n")
                run("ingest", payload=json.dumps(dict(hook, hook_event_name=phase)))
        timeline = run("show", "demo")
        print(timeline)
        ids = [row.split()[0] for row in timeline.splitlines() if " PostToolUse " in row]
        if len(ids) != 2 or sample.read_text() != "red\n":
            raise RuntimeError("Missing edit history")
        for event, delta in zip(ids, ["-red\n+blue", "-blue\n+red"]):
            diff = run("diff", event)
            if delta not in diff:
                raise RuntimeError("Unexpected diff")
            print(diff)


if __name__ == "__main__":
    demo()
