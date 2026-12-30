"""Exercise Claude Code against a local Anthropic-compatible model server."""
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time


def smoke(root):
    binary = Path(sys.argv[1]).resolve(strict=True)
    repo = root / "repo"
    subprocess.run(["git", "init", "-q", repo], check=True)
    sample = repo / "sample.txt"
    sample.write_text("red\n")
    settings = root / "hooks.json"
    settings.write_bytes(subprocess.check_output([binary, "hooks"]))
    env = dict(os.environ, STEPPRINT_HOME=str(root / "store"),
               CLAUDE_CONFIG_DIR=str(root / "claude"),
               CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1",
               ANTHROPIC_BASE_URL="http://127.0.0.1:" + os.getenv("TEST_PORT", "18765"),
               ANTHROPIC_AUTH_TOKEN="local", ANTHROPIC_API_KEY="local")
    if os.name == "nt":
        env.setdefault("CLAUDE_CODE_GIT_BASH_PATH",
                       r"C:\Program Files\Git\bin\bash.exe")
    result = subprocess.run([shutil.which("claude") or "claude", "-p",
        "--settings", settings, "--setting-sources", "", "--model", "local",
        "--tools", "Read,Edit", "--allowedTools", "Read", "Edit",
        "--max-turns", "4", "--no-session-persistence",
        "--", f"Use Read on {sample} then Edit that file to replace red with blue. Then stop."],
        cwd=repo, env=env, timeout=240)
    time.sleep(1)

    def review(*args):
        return subprocess.check_output([binary, *args], cwd=repo, env=env, text=True)

    sessions = review("list")
    if not sessions:
        raise RuntimeError("Claude delivered no recorded events")
    timeline = review("show", sessions.split()[0])
    print(timeline)
    for line in timeline.splitlines():
        if " PostToolUse Edit success " in line:
            diff = review("diff", line.split()[0])
            print(diff)
            if "-red" in diff and "+blue" in diff and sample.read_text().strip() == "blue":
                result.check_returncode()
                return
    raise RuntimeError("Expected a completed red-to-blue edit")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(dir=Path.cwd() / ".tools") as tmp:
        smoke(Path(tmp))
