"""Local integration test using real Codex hooks and scripted loopback responses."""

import json
from capture_report import check_live, fault_cases
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import threading
import uuid
import sys
from time import monotonic
from http.server import BaseHTTPRequestHandler, HTTPServer


PATCH = """*** Begin Patch
*** Update File: sample.txt
@@
-red
+blue
*** Add File: second.txt
+ok
*** End Patch"""


def patch_command(patch):
    return f"apply_patch <<'PATCH'\n{patch}\nPATCH"


class ScriptedProvider(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path.split("?")[0] != "/v1/responses":
            self.send_error(404)
            return
        self.rfile.read(int(self.headers["Content-Length"]))
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        self.emit("response.created", response=dict(id="resp_test", status="in_progress", output=[]))
        if self.server.calls < len(self.server.commands):
            command = self.server.commands[self.server.calls]
            item = dict(type="function_call", name="exec_command", call_id=f"call{self.server.calls+1}",
                        arguments=json.dumps(dict(cmd=command)))
        else:
            item = dict(type="message", role="assistant", content=[dict(type="output_text", text="done")])
        self.server.calls += 1
        self.emit("response.output_item.done", output_index=0, item=item)
        self.emit("response.completed", response=dict(id="resp_test", status="completed", output=[item]))

    def emit(self, event, **fields):
        data = json.dumps(dict(type=event, **fields))
        self.wfile.write(f"event: {event}\ndata: {data}\n\n".encode())


def send(proc, **message):
    print(json.dumps(message), file=proc.stdin, flush=True)


def request(proc, number, method, **params):
    send(proc, id=number, method=method, params=params)
    for line in proc.stdout:
        reply = json.loads(line)
        if "id" not in reply:
            continue
        if reply["id"] != number or "result" not in reply:
            raise RuntimeError(reply.get("error", "unexpected server request"))
        return reply["result"]
    raise RuntimeError("Codex closed the connection")


def start(cli, repo, env):
    proc = subprocess.Popen([cli, "app-server", "--listen", "stdio://"], cwd=repo, env=env,
                            stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, encoding="utf8")
    request(proc, 1, "initialize", clientInfo=dict(name="stepprint", version="1"),
            capabilities=dict(experimentalApi=True))
    send(proc, method="initialized", params={})
    return proc


def trust_generated_hooks(cli, repo, env, home, exe):
    proc = start(cli, repo, env)
    try:
        hooks = request(proc, 2, "hooks/list", cwds=[str(repo)])["data"][0]["hooks"]
        expected_command = ('& ' if os.name == 'nt' else '') + f'"{exe.as_posix()}" ingest'
        if not hooks:
            raise RuntimeError("No generated hooks found")
        with (home / "config.toml").open("a", encoding="utf8") as config:
            for hook in hooks:
                if (not Path(hook["sourcePath"]).samefile(repo / ".codex" / "hooks.json") or
                        hook["command"] != expected_command):
                    raise RuntimeError("Unexpected hook in temporary configuration")
                config.write(f"[hooks.state.{json.dumps(hook['key'])}]\n")
                config.write(f"trusted_hash = {json.dumps(hook['currentHash'])}\n")
    finally:
        proc.terminate()
        proc.wait(timeout=10)


def run_turn(proc, repo, reversal, demo=False):
    result = request(proc, 3, "thread/start", cwd=str(repo), modelProvider="stepprint_local",
                     model="local", sandbox="workspace-write", approvalPolicy="never",
                     ephemeral=True)
    if result["sandbox"]["type"] != "workspaceWrite" or result["approvalPolicy"] != "never":
        raise RuntimeError("Codex did not select workspace-write with approvals disabled")
    thread = result["thread"]["id"]
    prompt = "Change red to blue in sample.txt and create second.txt containing ok."
    if demo:
        prompt = "Change blue to green in sample.txt using apply_patch."
    if reversal:
        prompt = "Change red to blue, run exit 1, then restore red in sample.txt."
    request(proc, 4, "turn/start", threadId=thread, input=[dict(type="text", text=prompt)])
    failure_seen = False
    for line in proc.stdout:
        event = json.loads(line)
        method = event.get("method")
        params = event.get("params", {})
        if method == "item/completed" and params["item"]["type"] == "commandExecution":
            item = params["item"]
            if item.get("exitCode") == 1 and "exit 1" in item["command"]:
                failure_seen = True
        if method == "item/started" and params["item"]["type"] == "fileChange":
            paths = [Path(c["path"]) for c in params["item"]["changes"]]
            expected = {repo / "sample.txt"}
            if not reversal and not demo:
                expected.add(repo / "second.txt")
            if len(paths) != len(expected) or set(paths) != expected:
                raise RuntimeError("Unexpected file changes")
            print("Codex patch:", [path.name for path in paths])
        if "id" in event and method:
            raise RuntimeError(f"Unexpected server request: {method}")
        if method == "turn/completed":
            if params["turn"]["status"] != "completed":
                raise RuntimeError("Codex turn failed")
            if reversal and not failure_seen:
                raise RuntimeError("Codex did not confirm the failing command")
            return thread
    raise RuntimeError("Missing turn completion")


def smoke(root, server, repo, reversal):
    name = "stepprint.exe" if os.name == "nt" else "stepprint"
    exe = Path(os.getenv("STEPPRINT_TEST_BINARY", name)).resolve(strict=True)
    cli = shutil.which("codex.exe" if os.name == "nt" else "codex")
    if not cli:
        raise RuntimeError("Install Codex CLI on PATH")
    home = root / "home"
    home.mkdir()
    subprocess.run(["git", "init", "-q", repo], check=True)
    (repo / "sample.txt").write_bytes(b"red\n")
    server.commands = [patch_command(PATCH)]
    if reversal:
        subprocess.run(["git", "add", "sample.txt"], cwd=repo, check=True)
        subprocess.run(["git", "-c", "user.name=Fixture", "-c", "user.email=test@example.invalid",
                        "commit", "--no-gpg-sign", "-qm", "Baseline"], cwd=repo, check=True)
        edit = PATCH.split("*** Add File:")[0] + "*** End Patch"
        undo = edit.replace("-red\n+blue", "-blue\n+red")
        server.commands = [patch_command(edit), "exit 1", patch_command(undo)]
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(("OPENAI_", "CODEX_", "CHATGPT_"))}
    env.update(CODEX_HOME=str(home), STEPPRINT_HOME=str(root / "db"), RUST_LOG="error")
    started = monotonic()
    def setup(*args):
        return subprocess.check_output([exe, *args], env=env, cwd=repo, text=True)

    config_path = repo / ".codex" / "hooks.json"
    setup("init", "--dry-run")
    if config_path.exists():
        raise RuntimeError("Preview wrote hooks")
    setup("init")
    original = config_path.read_bytes()
    setup("init")
    if original != config_path.read_bytes():
        raise RuntimeError("Repeated setup changed the hooks")
    setup("doctor")
    project = str(repo).lower() if os.name == "nt" else str(repo)
    platform_settings = '[windows]\nsandbox = "unelevated"' if os.name == "nt" else ""
    (home / "config.toml").write_text(f"""model_provider = "stepprint_local"
model = "local"
sandbox_mode = "workspace-write"
{platform_settings}
[model_providers.stepprint_local]
name = "StepPrint local"
base_url = "http://127.0.0.1:{server.server_port}/v1"
wire_api = "responses"
requires_openai_auth = false
request_max_retries = 0
stream_max_retries = 0
[features]
plugins = false
[analytics]
enabled = false
[projects.{json.dumps(project, ensure_ascii=False)}]
trust_level = "trusted"
""", encoding="utf8")
    trust_generated_hooks(cli, repo, env, home, exe)
    proc = start(cli, repo, env)
    try:
        session = run_turn(proc, repo, reversal)
    finally:
        proc.stdin.close()
        try:
            proc.wait(timeout=15)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()

    def run(*args):
        return subprocess.check_output([exe, *args], env=env, text=True)

    setup("uninstall", "--dry-run")
    if original != config_path.read_bytes():
        raise RuntimeError("Uninstall preview changed the hooks")
    setup("uninstall")
    # The disposable repo started without a config. Keep the clean-tree
    # assertion strict by removing only the verified empty fixture.
    if json.loads(config_path.read_text()) != {"hooks": {}}:
        raise RuntimeError("Unexpected configuration after uninstall")
    config_path.unlink()
    check_live(env, session, reversal)
    timeline = run("show", session)
    print("Recorded", len(timeline.splitlines()), "timeline lines")
    edits = [line.split()[0] for line in timeline.splitlines() if " PostToolUse apply_patch " in line]
    if reversal:
        commands = [line for line in timeline.splitlines() if ' PostToolUse Bash ' in line
                    and '"exit 1' in line]
        if len(commands) != 1 or not any(status in commands[0] for status in
                                         (" Bash failed ", " Bash exit-unknown ")):
            raise RuntimeError("Incorrect failure reporting: " + timeline)
        print("Codex exit 1, StepPrint:", commands[0].split()[5])
        if len(edits) != 2 or server.calls != 4:
            raise RuntimeError("Expected two edits and four loopback requests")
        for event, delta in zip(edits, ["-red\n+blue\n", "-blue\n+red\n"]):
            if delta not in run("diff", event):
                raise RuntimeError("Missing intermediate edit")
        if (repo / "sample.txt").read_bytes() != b"red\n" or subprocess.check_output(
                ["git", "status", "--porcelain"], cwd=repo):
            raise RuntimeError("Expected clean Git tree")
        fault_cases(exe, env, repo)
        return
    if " PreToolUse Bash " in timeline and " PostToolUse Bash " not in timeline:
        if "Next patch diff IDs: " + ", ".join(edits) + "." not in timeline:
            raise RuntimeError("Missing patch references for the shell wrapper")
    if "PermissionRequest" in timeline:
        raise RuntimeError("Expected the first sandboxed write to succeed without approval")
    if len(edits) != 2 or server.calls != 2:
        raise RuntimeError("Expected two completed file events and two local requests")
    for name, content, delta in [("sample.txt", "blue\n", "-red\n+blue\n"),
                                 ("second.txt", "ok\n", "+ok\n")]:
        diff = next(run("diff", line.split()[0]) for line in timeline.splitlines()
                    if " PostToolUse apply_patch " in line and name in line)
        print(diff)
        if "STEPPRINT_INSTALL_START" in env:
            elapsed = monotonic() - float(env.pop("STEPPRINT_INSTALL_START"))
            print(f"Verified download through first diff: {elapsed:.2f}s")
            if elapsed >= 300:
                raise RuntimeError("Five-minute automated target missed")
        print(f"Automated init to diff: {monotonic()-started:.2f}s")
        if (repo / name).read_text() != content or delta not in diff:
            raise RuntimeError(f"Incorrect file or diff for {name}")


def retry_readonly(func, path, info):
    if not isinstance(info[1], PermissionError) or func is not os.unlink:
        raise info[1]
    os.chmod(path, 0o600)
    func(path)


def scenario(reversal):
    with tempfile.TemporaryDirectory() as directory, HTTPServer(("127.0.0.1", 0), ScriptedProvider) as server:
        server.calls = 0
        threading.Thread(target=server.serve_forever, daemon=True).start()
        # Python 3.13 creates TemporaryDirectory with an OWNER RIGHTS ACL on
        # Windows. The restricted Codex token needs the inherited user ACE too.
        # Keep the private profile separate from the disposable working tree.
        repo = Path(tempfile.gettempdir()).resolve() / f"stepprint-{uuid.uuid4().hex}"
        repo.mkdir(mode=0o755 if os.name == "nt" else 0o700)
        try:
            smoke(Path(directory).resolve(), server, repo, reversal)
        finally:
            server.shutdown()
            shutil.rmtree(repo, onerror=retry_readonly)


def quickstart_test(cli, directory, binary):
    repo = Path(directory)
    env = dict(os.environ)
    home = Path(env["CODEX_HOME"])
    trust_generated_hooks(cli, repo, env, home, Path(binary))
    proc = start(cli, repo, env)
    try:
        run_turn(proc, repo, False, demo=True)
    finally:
        proc.stdin.close()
        try:
            proc.wait(timeout=15)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()


if __name__ == "__main__":
    if len(sys.argv) == 4:
        quickstart_test(*sys.argv[1:])
    elif len(sys.argv) == 1:
        scenario(False)
        scenario(True)
    else:
        raise SystemExit("Expected CLI, disposable repo and recorder paths")
