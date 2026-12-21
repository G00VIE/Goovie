# Goovie Publishing & Distribution Guide

Every `v*` git tag pushed to `G00VIE/Goovie` automatically triggers `.github/workflows/release.yml`, which runs:
1. `go test -race` + `go vet`
2. **GoReleaser v2**: archives (`.tar.gz` / `.zip`), raw binaries (`goovie-<os>-<arch>`), `checksums.txt`, and native Linux packages (`.deb`, `.rpm`, `.apk`)
3. **PyPI Binary Wheels**: 5 platform-tagged `.whl` files attached to the GitHub Release (and optionally published to PyPI via Trusted Publishing)
4. **Flatpak Bundle**: `goovie-x86_64.flatpak` attached to the GitHub Release

---

## One-Time Setup: PyPI (`pip install goovie` / `pipx install goovie` / `uvx goovie`)

1. Sign in to [pypi.org](https://pypi.org) and go to **Account Settings -> Publishing -> Add a new pending publisher**:
   - **PyPI Project Name**: `goovie`
   - **Owner**: `G00VIE`
   - **Repository name**: `Goovie`
   - **Workflow name**: `release.yml`
   - **Environment name**: `pypi`
2. In GitHub (`G00VIE/Goovie` -> **Settings -> Environments**), create an environment named `pypi`.
3. In GitHub (`G00VIE/Goovie` -> **Settings -> Secrets and variables -> Actions -> Variables**), add repository variable:
   - `ENABLE_PYPI_PUBLISH` = `true`
4. On the next `v*` tag release (or manual `workflow_dispatch`), GitHub Actions automatically mints a short-lived OIDC token and publishes all 5 binary wheels to PyPI with Sigstore attestations. Zero API keys required.

---

## Optional: Arch Linux AUR (`goovie-bin`)

1. Register an account on [aur.archlinux.org](https://aur.archlinux.org) and upload your SSH public key.
2. Clone the empty AUR repo: `git clone ssh://aur@aur.archlinux.org/goovie-bin.git`.
3. Copy `packaging/aur/PKGBUILD`, update `pkgver` and `sha256sums_*` from the release `checksums.txt`, generate `.SRCINFO` (`makepkg --printsrcinfo > .SRCINFO`), and `git push`.
4. To automate AUR updates in GoReleaser, add the `aurs:` block to `.goreleaser.yaml` and store your AUR private key in GitHub secret `AUR_SSH_PRIVATE_KEY`.

---

## Optional: Homebrew Tap & Scoop Bucket

1. Create public repositories `G00VIE/homebrew-tap` (for `brew install G00VIE/tap/goovie`) and `G00VIE/scoop-bucket` (for `scoop bucket add goovie https://github.com/G00VIE/scoop-bucket && scoop install goovie`).
2. Add a fine-grained PAT with write access to those repos as GitHub secret `TAP_GITHUB_TOKEN`.
3. Add `homebrew_casks:` and `scoops:` blocks to `.goreleaser.yaml` referencing `G00VIE/homebrew-tap` and `G00VIE/scoop-bucket`.

---

## Local Auto-Scheduled Weekly Releases (`systemd --user`)

The weekly release train is controlled by `.github/release-train.json` and `scripts/release-next.sh`:

```bash
# Check current queue status
./scripts/release-next.sh --status

# Preview the next release without modifying git
./scripts/release-next.sh --dry-run

# Execute the next weekly release manually
./scripts/release-next.sh --execute

# Check next scheduled systemd trigger
systemctl --user list-timers goovie-release-train.timer
cat ~/.goovie/release-train.log
```
