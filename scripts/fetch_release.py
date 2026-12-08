#!/usr/bin/env python3
"""Fetch and verify one explicitly selected Garuda release archive."""
import argparse
from contextlib import contextmanager
import hashlib
import os
from pathlib import Path
import platform
import re
import shutil
import tempfile
from urllib.request import urlopen

from sync_docs_from_manifest import validate_release_tag

GITHUB_RELEASES = "https://github.com/myshra777-ai/garuda/releases/download"
SYSTEMS = {"Linux": "linux", "Darwin": "darwin", "Windows": "windows"}
ARCHES = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}


@contextmanager
def asset(tag, name, local_assets):
    if local_assets:
        with (local_assets / name).open("rb") as stream:
            yield stream
    else:
        with urlopen(f"{GITHUB_RELEASES}/{tag}/{name}", timeout=60) as stream:
            yield stream


def fetch(tag, system, arch, output, local_assets=None):
    validate_release_tag(tag)
    ext = "zip" if system == "windows" else "tar.gz"
    name = f"garuda-{tag}-{system}-{arch}.{ext}"
    with asset(tag, "SHA256SUMS.txt", local_assets) as stream:
        manifest = stream.read(1_000_001)
    if len(manifest) > 1_000_000:
        raise ValueError("checksum manifest is too large")
    hashes = [
        match[1]
        for line in manifest.decode("ascii").splitlines()
        if (match := re.fullmatch(r"([a-fA-F0-9]{64}) [ *]" + re.escape(name), line))
    ]
    if len(hashes) != 1:
        raise ValueError(f"expected one checksum for {name}")
    output.mkdir(parents=True, exist_ok=True)
    destination = output / name
    if destination.exists():
        raise FileExistsError(destination)
    with tempfile.TemporaryDirectory(dir=output) as staging:
        temporary = Path(staging) / name
        with asset(tag, name, local_assets) as source, temporary.open("xb") as target:
            shutil.copyfileobj(source, target)
        with temporary.open("rb") as stream:
            digest = hashlib.file_digest(stream, "sha256").hexdigest()
        if digest != hashes[0].lower():
            raise ValueError("archive SHA-256 mismatch")
        os.link(temporary, destination)
    return destination


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--os", choices=SYSTEMS.values(), default=SYSTEMS.get(platform.system()))
    parser.add_argument("--arch", choices={"amd64", "arm64"}, default=ARCHES.get(platform.machine().lower()))
    parser.add_argument("--output", type=Path, default=Path("."))
    parser.add_argument("--assets-dir", type=Path, help="verify local staged release assets without downloading")
    args = parser.parse_args()
    if not args.os or not args.arch:
        parser.error("unsupported system or architecture; specify the release target")
    try:
        print(fetch(args.tag, args.os, args.arch, args.output, args.assets_dir))
    except (ValueError, OSError) as exc:
        parser.exit(1, f"{exc}\n")


if __name__ == "__main__":
    main()
