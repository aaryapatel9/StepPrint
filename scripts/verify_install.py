"""Verify and exercise the actual release candidate in a clean install directory."""
import hashlib
import os
import platform
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import time
import zipfile


def install(root):
    started = time.monotonic()
    tag = "v1.0.0-rc.1"
    repository = os.environ["GITHUB_REPOSITORY"]
    system = platform.system().lower()
    arch = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64",
            "aarch64": "arm64"}[platform.machine().lower()]
    windows = system == "windows"
    suffix = "zip" if windows else "tar.gz"
    archive = root / f"stepprint-{tag}-{system}-{arch}.{suffix}"
    subprocess.run(["gh", "release", "download", tag, "--repo", repository, "--dir", root,
                    "--pattern", archive.name, "--pattern", archive.name + ".sha256"], check=True)
    checksum = archive.with_name(archive.name + ".sha256")
    if checksum.read_text().split() != [hashlib.sha256(archive.read_bytes()).hexdigest(), archive.name]:
        raise RuntimeError("Release archive checksum mismatch")
    subprocess.run(["gh", "attestation", "verify", archive, "--repo", repository,
                    "--signer-workflow", f"{repository}/.github/workflows/release.yml",
                    "--source-ref", f"refs/tags/{tag}"], check=True)
    target = root / "StepPrint install"
    target.mkdir()
    if windows:
        with zipfile.ZipFile(archive) as bundle:
            bundle.extractall(target)
    else:
        with tarfile.open(archive) as bundle:
            bundle.extractall(target, filter="data")
    exe = target / ("stepprint.exe" if windows else "stepprint")
    env = dict(os.environ, PATH=str(target) + os.pathsep + os.environ["PATH"],
               STEPPRINT_TEST_BINARY=str(exe), STEPPRINT_INSTALL_START=str(started))
    env.pop("GH_TOKEN", None)
    installed = shutil.which(exe.name, path=env["PATH"])
    if not installed or not exe.samefile(installed):
        raise RuntimeError("PATH did not select installed binary")
    subprocess.run([installed, "--help"], cwd=root, env=env, check=True)
    subprocess.run([sys.executable, "-B", "scripts/codex_smoke.py"], env=env, check=True)
    subprocess.run([sys.executable, "-B", "scripts/bench_hooks.py", "--binary", exe,
                    "--samples", "30"], env=env, check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        install(Path(folder).resolve())
