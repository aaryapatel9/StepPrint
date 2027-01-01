"""Build a native archive and test the verified, extracted executable."""
import hashlib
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
    subprocess.run([sys.executable, "-B", "scripts/codex_smoke.py"], env=env, check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        package(Path(folder).resolve())
