#!/usr/bin/env python3
"""Generate Homebrew Formula and Scoop manifest from GoReleaser checksums.txt."""

from __future__ import annotations

import argparse
import json
from pathlib import Path

REPO = "G00VIE/Goovie"
HOMEPAGE = f"https://github.com/{REPO}"
DESC = "Pure Go terminal streaming suite for Movies, TV Shows, Anime, and K-Drama"


def parse_checksums(path: Path) -> dict[str, str]:
    sums: dict[str, str] = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        parts = line.strip().split()
        if len(parts) >= 2:
            sums[parts[1]] = parts[0]
    return sums


def render_homebrew_formula(ver: str, sums: dict[str, str]) -> str:
    tag = f"v{ver}"
    base = f"{HOMEPAGE}/releases/download/{tag}"

    def sha(name: str) -> str:
        val = sums.get(name)
        if not val:
            raise KeyError(f"Missing checksum for {name}")
        return val

    return f'''class Goovie < Formula
  desc "{DESC}"
  homepage "{HOMEPAGE}"
  version "{ver}"
  license "MIT"

  depends_on "mpv"

  on_macos do
    if Hardware::CPU.arm?
      url "{base}/goovie_{ver}_darwin_arm64.tar.gz"
      sha256 "{sha(f'goovie_{ver}_darwin_arm64.tar.gz')}"
    else
      url "{base}/goovie_{ver}_darwin_amd64.tar.gz"
      sha256 "{sha(f'goovie_{ver}_darwin_amd64.tar.gz')}"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "{base}/goovie_{ver}_linux_arm64.tar.gz"
      sha256 "{sha(f'goovie_{ver}_linux_arm64.tar.gz')}"
    else
      url "{base}/goovie_{ver}_linux_amd64.tar.gz"
      sha256 "{sha(f'goovie_{ver}_linux_amd64.tar.gz')}"
    end
  end

  def install
    bin.install "goovie"
    man1.install "man/goovie.1" if File.exist?("man/goovie.1")
  end

  test do
    assert_match "goovie", shell_output("#{{bin}}/goovie --version")
  end
end
'''


def render_scoop_manifest(ver: str, sums: dict[str, str]) -> str:
    tag = f"v{ver}"
    win_zip = f"goovie_{ver}_windows_amd64.zip"
    sha = sums.get(win_zip)
    if not sha:
        raise KeyError(f"Missing checksum for {win_zip}")

    manifest = {
        "version": ver,
        "description": DESC,
        "homepage": HOMEPAGE,
        "license": "MIT",
        "architecture": {
            "64bit": {
                "url": f"{HOMEPAGE}/releases/download/{tag}/{win_zip}",
                "hash": sha,
            }
        },
        "bin": "goovie.exe",
        "suggest": {"MPV": ["extras/mpv"]},
        "checkver": "github",
        "autoupdate": {
            "architecture": {
                "64bit": {
                    "url": f"{HOMEPAGE}/releases/download/v$version/goovie_$version_windows_amd64.zip"
                }
            },
            "hash": {"url": "$baseurl/checksums.txt"},
        },
    }
    return json.dumps(manifest, indent=2) + "\n"


def main() -> int:
    parser = argparse.ArgumentParser(description="Render Homebrew Formula and Scoop manifest.")
    parser.add_argument("--version", required=True, help="Semver without leading v (e.g. 1.1.1)")
    parser.add_argument("--checksums", type=Path, required=True, help="Path to checksums.txt")
    parser.add_argument("--homebrew-out", type=Path, default=None, help="Output path for Formula/goovie.rb")
    parser.add_argument("--scoop-out", type=Path, default=None, help="Output path for bucket/goovie.json")
    args = parser.parse_args()

    ver = args.version.strip().lstrip("vV")
    sums = parse_checksums(args.checksums)

    if args.homebrew_out:
        args.homebrew_out.parent.mkdir(parents=True, exist_ok=True)
        args.homebrew_out.write_text(render_homebrew_formula(ver, sums), encoding="utf-8")
        print(f"Wrote {args.homebrew_out}")

    if args.scoop_out:
        args.scoop_out.parent.mkdir(parents=True, exist_ok=True)
        args.scoop_out.write_text(render_scoop_manifest(ver, sums), encoding="utf-8")
        print(f"Wrote {args.scoop_out}")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
