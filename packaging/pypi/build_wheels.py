#!/usr/bin/env python3
"""Build PEP 427 platform-specific binary wheels for Goovie (stdlib only)."""

from __future__ import annotations

import argparse
import base64
import csv
import hashlib
import io
import os
import platform
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import venv
import zipfile
from pathlib import Path

PACKAGE_NAME = "goovie"
DIST_NAME = "goovie"
REPO_URL = "https://github.com/G00VIE/Goovie"
SUMMARY = "Pure Go terminal streaming suite for Movies, TV Shows, Anime, and K-Drama"

PLATFORM_SPECS = [
    ("goovie-linux-amd64", "manylinux_2_17_x86_64.manylinux2014_x86_64", "goovie"),
    ("goovie-linux-arm64", "manylinux_2_17_aarch64.manylinux2014_aarch64", "goovie"),
    ("goovie-windows-amd64.exe", "win_amd64", "goovie.exe"),
    ("goovie-darwin-amd64", "macosx_10_15_x86_64", "goovie"),
    ("goovie-darwin-arm64", "macosx_11_0_arm64", "goovie"),
]

INIT_PY = '''"""Goovie: Pure Go terminal streaming suite."""

__version__ = "{version}"
'''

MAIN_PY = '''"""Console entrypoint delegating directly to the bundled Goovie binary."""

from __future__ import annotations

import os
import stat
import subprocess
import sys
from pathlib import Path


def _bundled_binary() -> Path:
    exe = "goovie.exe" if sys.platform == "win32" else "goovie"
    return Path(__file__).resolve().parent / "bin" / exe


def main() -> int:
    bin_path = _bundled_binary()
    if not bin_path.is_file():
        print(f"goovie binary not found at {bin_path}", file=sys.stderr)
        return 1

    if sys.platform == "win32":
        return subprocess.call([str(bin_path), *sys.argv[1:]])

    try:
        mode = bin_path.stat().st_mode
        if not (mode & stat.S_IXUSR):
            os.chmod(bin_path, mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
    except OSError:
        pass

    os.execv(str(bin_path), [str(bin_path), *sys.argv[1:]])
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
'''


def _sha256_digest(data: bytes) -> str:
    digest = hashlib.sha256(data).digest()
    encoded = base64.urlsafe_b64encode(digest).rstrip(b"=").decode("ascii")
    return f"sha256={encoded}"


def _normalize_pep440(version: str) -> str:
    return version.strip().lstrip("vV")


def _rewrite_for_pypi(readme_text: str) -> str:
    """Convert relative image/repo links into absolute GitHub URLs so PyPI renders cleanly."""
    raw_base = f"https://raw.githubusercontent.com/G00VIE/Goovie/main/"
    blob_base = f"https://github.com/G00VIE/Goovie/blob/main/"
    text = re.sub(
        r'src="(?!https?://|data:)([^"]+)"',
        lambda m: f'src="{raw_base}{m.group(1).lstrip("./")}"',
        readme_text,
    )
    text = re.sub(
        r'\]\((?!https?://|mailto:|#)([^)]+)\)',
        lambda m: f']({blob_base}{m.group(1).lstrip("./")})',
        text,
    )
    return text


def _build_metadata(version: str, readme_text: str) -> str:
    readme_text = _rewrite_for_pypi(readme_text)
    headers = [
        "Metadata-Version: 2.1",
        f"Name: {DIST_NAME}",
        f"Version: {version}",
        f"Summary: {SUMMARY}",
        f"Home-page: {REPO_URL}",
        f"Project-URL: Source, {REPO_URL}",
        f"Project-URL: Issues, {REPO_URL}/issues",
        "Author: G00VIE (talnz007)",
        "Author-email: Talhaniazai007@gmail.com",
        "License: MIT",
        "Requires-Python: >=3.8",
        "Classifier: Environment :: Console",
        "Classifier: License :: OSI Approved :: MIT License",
        "Classifier: Operating System :: POSIX :: Linux",
        "Classifier: Operating System :: MacOS",
        "Classifier: Operating System :: Microsoft :: Windows",
        "Classifier: Topic :: Multimedia :: Video",
        "Description-Content-Type: text/markdown",
    ]
    return "\n".join(headers) + "\n\n" + readme_text.strip() + "\n"


def _build_wheel_file(platform_tag: str) -> str:
    lines = [
        "Wheel-Version: 1.0",
        "Generator: goovie-wheel-builder (1.0)",
        "Root-Is-Purelib: false",
    ]
    for sub_tag in platform_tag.split("."):
        lines.append(f"Tag: py3-none-{sub_tag}")
    return "\n".join(lines) + "\n"


def build_wheel(
    binary_path: Path,
    version: str,
    platform_tag: str,
    binary_name: str,
    output_dir: Path,
    repo_root: Path,
) -> Path:
    pep_ver = _normalize_pep440(version)
    dist_info = f"{DIST_NAME}-{pep_ver}.dist-info"
    wheel_name = f"{DIST_NAME}-{pep_ver}-py3-none-{platform_tag}.whl"
    output_dir.mkdir(parents=True, exist_ok=True)
    wheel_path = output_dir / wheel_name

    readme_path = repo_root / "README.md"
    readme_text = readme_path.read_text(encoding="utf-8") if readme_path.is_file() else SUMMARY
    license_path = repo_root / "LICENSE"
    license_text = license_path.read_text(encoding="utf-8") if license_path.is_file() else "MIT License\n"

    entries: list[tuple[str, bytes, int]] = [
        (f"{PACKAGE_NAME}/__init__.py", INIT_PY.format(version=pep_ver).encode("utf-8"), 0o644),
        (f"{PACKAGE_NAME}/__main__.py", MAIN_PY.encode("utf-8"), 0o644),
        (f"{PACKAGE_NAME}/bin/{binary_name}", binary_path.read_bytes(), 0o755),
        (f"{dist_info}/METADATA", _build_metadata(pep_ver, readme_text).encode("utf-8"), 0o644),
        (f"{dist_info}/WHEEL", _build_wheel_file(platform_tag).encode("utf-8"), 0o644),
        (
            f"{dist_info}/entry_points.txt",
            b"[console_scripts]\ngoovie = goovie.__main__:main\n",
            0o644,
        ),
        (f"{dist_info}/LICENSE", license_text.encode("utf-8"), 0o644),
    ]

    record_rows: list[list[str]] = []
    with zipfile.ZipFile(wheel_path, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as zf:
        for arcname, data, mode in entries:
            zi = zipfile.ZipInfo(arcname, date_time=(2026, 1, 1, 0, 0, 0))
            zi.compress_type = zipfile.ZIP_DEFLATED
            zi.external_attr = (stat.S_IFREG | mode) << 16
            zf.writestr(zi, data)
            record_rows.append([arcname, _sha256_digest(data), str(len(data))])

        record_name = f"{dist_info}/RECORD"
        record_rows.append([record_name, "", ""])
        buf = io.StringIO()
        writer = csv.writer(buf, lineterminator="\n")
        writer.writerows(record_rows)
        zi = zipfile.ZipInfo(record_name, date_time=(2026, 1, 1, 0, 0, 0))
        zi.compress_type = zipfile.ZIP_DEFLATED
        zi.external_attr = (stat.S_IFREG | 0o644) << 16
        zf.writestr(zi, buf.getvalue().encode("utf-8"))

    return wheel_path


def _host_platform_tag() -> tuple[str, str]:
    sys_name = platform.system().lower()
    mach = platform.machine().lower()
    if sys_name == "linux":
        if mach in ("x86_64", "amd64"):
            return "manylinux_2_17_x86_64.manylinux2014_x86_64", "goovie"
        if mach in ("aarch64", "arm64"):
            return "manylinux_2_17_aarch64.manylinux2014_aarch64", "goovie"
    elif sys_name == "darwin":
        if mach in ("arm64", "aarch64"):
            return "macosx_11_0_arm64", "goovie"
        return "macosx_10_15_x86_64", "goovie"
    elif sys_name == "windows":
        return "win_amd64", "goovie.exe"
    raise RuntimeError(f"Unsupported host platform for wheel self-test: {sys_name}/{mach}")


def run_self_test(repo_root: Path, binary_override: Path | None) -> None:
    plat_tag, bin_name = _host_platform_tag()
    with tempfile.TemporaryDirectory(prefix="goovie-whl-test-") as tmp:
        tmp_path = Path(tmp)
        if binary_override is not None:
            bin_path = binary_override
        else:
            bin_path = tmp_path / bin_name
            subprocess.run(
                [
                    "go",
                    "build",
                    "-ldflags=-s -w -X main.version=0.0.0-test",
                    "-o",
                    str(bin_path),
                    "./cmd/goovie/",
                ],
                cwd=repo_root,
                check=True,
            )

        wheel_path = build_wheel(
            binary_path=bin_path,
            version="0.0.1",
            platform_tag=plat_tag,
            binary_name=bin_name,
            output_dir=tmp_path / "dist",
            repo_root=repo_root,
        )

        # Validate wheel archive entries & RECORD
        with zipfile.ZipFile(wheel_path, "r") as zf:
            names = set(zf.namelist())
            for req in ("goovie/__init__.py", "goovie/__main__.py", f"goovie/bin/{bin_name}", "goovie-0.0.1.dist-info/RECORD"):
                if req not in names:
                    raise AssertionError(f"Missing expected entry {req} in wheel")

        # Install wheel into isolated venv and run `goovie --version`
        venv_dir = tmp_path / "venv"
        if shutil.which("uv"):
            subprocess.run(["uv", "venv", str(venv_dir)], check=True, stdout=subprocess.DEVNULL)
            subprocess.run(
                ["uv", "pip", "install", "--python", str(venv_dir / ("Scripts/python.exe" if sys.platform == "win32" else "bin/python")), "--no-deps", str(wheel_path)],
                check=True,
                stdout=subprocess.DEVNULL,
            )
        else:
            venv.create(venv_dir, with_pip=True)
            pip_bin = venv_dir / ("Scripts/pip.exe" if sys.platform == "win32" else "bin/pip")
            subprocess.run(
                [str(pip_bin), "install", "--no-deps", "--no-index", str(wheel_path)],
                check=True,
                stdout=subprocess.DEVNULL,
            )

        goovie_cli = venv_dir / ("Scripts/goovie.exe" if sys.platform == "win32" else "bin/goovie")
        res = subprocess.run([str(goovie_cli), "--version"], check=True, capture_output=True, text=True)
        if not res.stdout.strip().startswith("goovie "):
            raise AssertionError(f"Unexpected goovie --version output: {res.stdout!r}")
        size_mb = wheel_path.stat().st_size / (1024 * 1024)
        print(f"OK: {wheel_path.name} ({size_mb:.1f} MB) -> {res.stdout.strip()}")


def main() -> int:
    parser = argparse.ArgumentParser(description="Build Goovie PEP 427 binary wheels.")
    parser.add_argument("--version", default="0.0.1", help="Release version (e.g. 1.1.0 or v1.1.0)")
    parser.add_argument("--input-dir", type=Path, default=Path("build"), help="Directory containing goovie-<os>-<arch> binaries")
    parser.add_argument("--output-dir", type=Path, default=Path("wheelhouse"), help="Output directory for .whl files")
    parser.add_argument("--binary", type=Path, default=None, help="Binary path for --test mode")
    parser.add_argument("--test", action="store_true", help="Build and live-test a wheel in a temporary venv")
    args = parser.parse_args()

    repo_root = Path(__file__).resolve().parents[2]
    if args.test:
        run_self_test(repo_root, args.binary)
        return 0

    built = []
    for src_name, plat_tag, dst_bin_name in PLATFORM_SPECS:
        src_path = args.input_dir / src_name
        if not src_path.is_file():
            continue
        whl = build_wheel(src_path, args.version, plat_tag, dst_bin_name, args.output_dir, repo_root)
        size_mb = whl.stat().st_size / (1024 * 1024)
        print(f"Built {whl.name} ({size_mb:.1f} MB)")
        built.append(whl)

    if not built:
        print(f"No Goovie binaries found in {args.input_dir}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
