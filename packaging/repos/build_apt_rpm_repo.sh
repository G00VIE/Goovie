#!/usr/bin/env bash
set -euo pipefail

# Build a zero-account static APT (Debian/Ubuntu) and RPM/DNF (Fedora/RHEL) repository
# suitable for hosting on GitHub Pages at https://g00vie.github.io/packages/

ASSETS_DIR="${1:?Usage: $0 <dir-with-deb-and-rpm> <output-repo-dir> [version]}"
OUT_DIR="${2:?Usage: $0 <dir-with-deb-and-rpm> <output-repo-dir> [version]}"
VERSION="${3:-latest}"

mkdir -p "${OUT_DIR}/apt/pool/main" "${OUT_DIR}/rpm/packages"

# Copy .deb and .rpm packages into pool/packages (preserving older releases if OUT_DIR is an existing clone)
cp -f "${ASSETS_DIR}"/*.deb "${OUT_DIR}/apt/pool/main/" 2>/dev/null || true
cp -f "${ASSETS_DIR}"/*.rpm "${OUT_DIR}/rpm/packages/" 2>/dev/null || true

# 1. Build APT repository metadata
(
  cd "${OUT_DIR}/apt"
  dpkg-scanpackages --multiversion pool/main > Packages
  gzip -k -f Packages
  cat > Release <<EOF
Origin: G00VIE
Label: Goovie APT Repository
Suite: stable
Codename: stable
Architectures: amd64 arm64
Components: main
Description: Official Goovie Debian/Ubuntu package repository
Date: $(LC_ALL=C date -Ru)
EOF
  {
    echo "SHA256:"
    for f in Packages Packages.gz; do
      printf " %s %16d %s\n" "$(sha256sum "$f" | awk '{print $1}')" "$(wc -c < "$f")" "$f"
    done
  } >> Release
)

# 2. Build RPM/DNF repository metadata
createrepo_c --update "${OUT_DIR}/rpm"

# 3. Generate repo helper files & landing page
cat > "${OUT_DIR}/apt/goovie.list" <<'EOF'
deb [trusted=yes] https://g00vie.github.io/packages/apt/ ./
EOF

cat > "${OUT_DIR}/rpm/goovie.repo" <<'EOF'
[goovie]
name=Goovie Repository
baseurl=https://g00vie.github.io/packages/rpm/
enabled=1
gpgcheck=0
EOF

cat > "${OUT_DIR}/index.html" <<EOF
<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>Goovie Linux Package Repository</title></head>
<body style="font-family:monospace;max-width:760px;margin:2rem auto;padding:0 1rem;background:#111;color:#eee">
  <h1>Goovie Official Linux Packages (${VERSION})</h1>
  <h2>Fedora / RHEL / openSUSE (DNF)</h2>
  <pre>sudo curl -fsSL https://g00vie.github.io/packages/rpm/goovie.repo -o /etc/yum.repos.d/goovie.repo
sudo dnf install goovie</pre>
  <h2>Debian / Ubuntu (APT)</h2>
  <pre>sudo curl -fsSL https://g00vie.github.io/packages/apt/goovie.list -o /etc/apt/sources.list.d/goovie.list
sudo apt update && sudo apt install goovie</pre>
  <p><a style="color:#9cf" href="https://github.com/G00VIE/Goovie">github.com/G00VIE/Goovie</a></p>
</body>
</html>
EOF

touch "${OUT_DIR}/.nojekyll"
echo "Built static APT & RPM repositories in ${OUT_DIR}"
