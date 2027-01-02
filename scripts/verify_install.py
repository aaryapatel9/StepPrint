"""Verify and exercise the actual release in a clean install directory."""
import hashlib
import os
import platform
import re
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import time
import zipfile


from package_test import build_driver, verify_quickstart


def install(root, tag):
    if not re.fullmatch(r'v[0-9]+[.][0-9]+[.][0-9]+(-rc[.][0-9]+)?', tag):
        raise ValueError('Invalid release tag')
    driver, cli = build_driver(root, platform.system().lower())
    started = time.monotonic()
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
               STEPPRINT_TEST_BINARY=str(exe))
    env.pop("GH_TOKEN", None)
    verify_quickstart(root, exe, env, driver, cli, started)
    installed = shutil.which(exe.name, path=env["PATH"])
    if not installed or not exe.samefile(installed):
        raise RuntimeError("PATH did not select installed binary")
    subprocess.run([installed, "--help"], cwd=root, env=env, check=True)
    subprocess.run([sys.executable, "-B", "scripts/codex_smoke.py"], env=env, check=True)
    subprocess.run([sys.executable, "-B", "scripts/bench_hooks.py", "--binary", exe,
                    "--samples", "30"], env=env, check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        install(Path(folder).resolve(), os.environ["STEPPRINT_RELEASE"])
