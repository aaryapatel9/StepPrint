"""Build a native archive and test the verified, extracted executable."""
import hashlib
import shutil
import time
import os
import re
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import zipfile


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def package(root):
    system, arch = subprocess.check_output(["go", "env", "GOOS", "GOARCH"], text=True).split()
    name = "stepprint.exe" if system == "windows" else "stepprint"
    binary = root / name
    subprocess.run(["go", "build", "-trimpath", "-o", binary, "."], check=True)
    out = Path("dist")
    out.mkdir(exist_ok=True)
    suffix = "zip" if system == "windows" else "tar.gz"
    version = os.getenv("STEPPRINT_RELEASE", "snapshot")
    if not re.fullmatch(r"v[0-9]+[.][0-9]+[.][0-9]+(-rc[.][0-9]+)?|snapshot", version):
        raise ValueError("Invalid release version")
    archive = out / f"stepprint-{version}-{system}-{arch}.{suffix}"
    files = [binary, Path("LICENSE"), Path("README.md"), Path("docs/event-v1.schema.json")]
    if system == "windows":
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as bundle:
            for path in files:
                bundle.write(path, path.name)
    else:
        with tarfile.open(archive, "w:gz") as bundle:
            for path in files:
                bundle.add(path, arcname=path.name)
    checksum = archive.with_name(archive.name + ".sha256")
    checksum.write_text(f"{digest(archive)}  {archive.name}\n", encoding="ascii")
    if checksum.read_text().split()[0] != digest(archive):
        raise RuntimeError("Archive checksum mismatch")
    driver, cli = build_driver(root, system)
    started = time.monotonic()
    target = root / "installed copy"
    target.mkdir()
    if system == "windows":
        with zipfile.ZipFile(archive) as bundle:
            bundle.extractall(target)
    else:
        with tarfile.open(archive) as bundle:
            bundle.extractall(target, filter="data")
    installed = target / name
    if digest(installed) != digest(binary):
        raise RuntimeError("Installed executable differs from build")
    env = dict(os.environ, STEPPRINT_TEST_BINARY=str(installed))
    verify_quickstart(root, installed, env, driver, cli, started)
    subprocess.run([sys.executable, "-B", "scripts/codex_smoke.py"], env=env, check=True)


def build_driver(root, system):
    # Build the terminal driver before the installation timer starts.
    driver = root / "test driver"
    driver.mkdir()
    cli_name = "codex.exe" if system == "windows" else "codex"
    cli = shutil.which(cli_name)
    if not cli:
        raise RuntimeError("Codex CLI is missing")
    subprocess.run(["go", "build", "-o", driver / cli_name, "scripts/testdata/terminal.go"], check=True)
    return driver, cli


def verify_quickstart(root, installed, env, driver, cli, started):
    target, name = installed.parent, installed.name
    test_env = dict(env, PATH=os.pathsep.join([str(target), str(driver), env["PATH"]]),
                    FIXTURE_CODEX=cli, FIXTURE_PYTHON=sys.executable,
                    FIXTURE_SCRIPT=str(Path("scripts/codex_smoke.py").resolve()))
    clean = root / "clean project"
    clean.mkdir()
    # Windows may search the checkout before PATH. Probe from the clean fixture.
    selected = subprocess.check_output([sys.executable, "-I", "-c",
        "import shutil,sys; print(shutil.which(sys.argv[1]))", name],
        cwd=clean, env=test_env, text=True).strip()
    if not selected or not installed.samefile(selected):
        raise RuntimeError("Wrong executable on PATH")
    check = subprocess.run([selected, "quickstart"], env=test_env, cwd=clean, text=True,
                           stdout=subprocess.PIPE, timeout=180)
    print(check.stdout, flush=True)
    check.check_returncode()
    if "-blue\n+green" not in check.stdout or "Verified demo" not in check.stdout:
        raise RuntimeError("Installed quickstart failed to print its recorded edit")
    elapsed = time.monotonic() - started
    print(f"Install start to verified quickstart diff: {elapsed:.2f}s", flush=True)
    if elapsed >= 300:
        raise RuntimeError("Automated setup exceeded five minutes")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        package(Path(folder).resolve())
