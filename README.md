<p align="center">
  <img src="https://raw.githubusercontent.com/G00VIE/Goovie/main/internal/assets/logos/goovie_logo.gif" alt="Goovie Logo" width="600">
</p>

<p align="center">
  <a href="https://github.com/G00VIE/Goovie/releases/latest"><img src="https://img.shields.io/github/v/release/G00VIE/Goovie?style=flat-square&color=7C3AED" alt="Latest Release"></a>
  <a href="https://pypi.org/project/goovie/"><img src="https://img.shields.io/pypi/v/goovie?style=flat-square&color=2563EB" alt="PyPI Version"></a>
  <a href="https://github.com/G00VIE/Goovie/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/G00VIE/Goovie/ci.yml?branch=main&style=flat-square&label=CI" alt="CI Status"></a>
  <a href="https://github.com/G00VIE/Goovie/blob/main/LICENSE"><img src="https://img.shields.io/github/license/G00VIE/Goovie?style=flat-square" alt="MIT License"></a>
  <img src="https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.25+">
</p>

# Goovie

> *"Because why wait 45 minutes for a torrent to download when you can just stream it immediately in terminal glory?"*

**Goovie** is a fast, aesthetic terminal streaming suite written in 100% pure **Go**. Stream **Movies**, **TV Shows**, **Anime**, and **K-Drama** straight from your terminal into `mpv` — zero Node.js, zero bloat.

---

## Table of Contents

- [Install in 10 Seconds (All One-Liners)](#install-in-10-seconds)
  - [Windows](#windows)
  - [macOS](#macos)
  - [Linux (APT / DNF / Flatpak / Alpine / Arch)](#linux)
  - [Python (`pipx` / `uvx` / `pip`) & Go](#python--go)
  - [Updating Goovie](#updating-goovie)
- [Highlights](#highlights)
- [Controls & Keybindings](#controls--keybindings)
- [System Requirements](#system-requirements)
- [Manual Installation (mpv / Prowlarr / FlareSolverr)](#manual-installation)
- [Building from Source](#building-from-source)
- [Acknowledgements](#acknowledgements)

---

## Install in 10 Seconds

> **Note on `mpv`:** Goovie requires `mpv` for video playback (installed automatically with `brew`, `.deb`, `.rpm`, and Alpine `.apk`):
> * **Ubuntu/Debian:** `sudo apt install mpv` • **Fedora:** `sudo dnf install mpv` • **Arch:** `sudo pacman -S mpv`
> * **macOS:** `brew install mpv` • **Windows:** `winget install shinchiro.mpv` *(or press `[1]` inside Goovie Setup!)*

### Windows

```powershell
# Scoop (recommended package manager)
scoop bucket add goovie https://github.com/G00VIE/scoop-bucket; scoop install goovie

# PowerShell 1-line installer (SHA256 verified + adds to User PATH)
irm https://raw.githubusercontent.com/G00VIE/Goovie/main/packaging/install.ps1 | iex

# Direct .exe download (latest release)
curl.exe -fsSL -o goovie.exe https://github.com/G00VIE/Goovie/releases/latest/download/goovie-windows-amd64.exe
```

### macOS

```bash
# Homebrew (installs mpv automatically)
brew install G00VIE/tap/goovie

# Universal 1-line installer (Apple Silicon & Intel, SHA256 verified)
curl -fsSL https://raw.githubusercontent.com/G00VIE/Goovie/main/packaging/install.sh | bash
```

### Linux

```bash
# Universal 1-line installer (amd64 & arm64, SHA256 verified)
curl -fsSL https://raw.githubusercontent.com/G00VIE/Goovie/main/packaging/install.sh | bash

# Fedora / RHEL / openSUSE (DNF repo — auto-updates via dnf upgrade)
sudo curl -fsSL https://g00vie.github.io/packages/rpm/goovie.repo -o /etc/yum.repos.d/goovie.repo && sudo dnf install -y goovie

# Ubuntu / Debian (APT repo — auto-updates via apt upgrade)
sudo curl -fsSL https://g00vie.github.io/packages/apt/goovie.list -o /etc/apt/sources.list.d/goovie.list && sudo apt update && sudo apt install -y goovie

# Homebrew on Linux
brew install G00VIE/tap/goovie

# Flatpak (x86_64 self-hosted bundle)
curl -fsSL -o goovie-x86_64.flatpak https://github.com/G00VIE/Goovie/releases/latest/download/goovie-x86_64.flatpak && flatpak install --user -y goovie-x86_64.flatpak && flatpak run io.github.g00vie.Goovie

# Arch Linux (build from PKGBUILD)
curl -fsSL -o PKGBUILD https://raw.githubusercontent.com/G00VIE/Goovie/main/packaging/aur/PKGBUILD && makepkg -si

# Alpine Linux .apk (server/container package — NOT Android)
VER=$(curl -fsSL https://api.github.com/repos/G00VIE/Goovie/releases/latest | sed -n 's/.*"tag_name": *"v\([^"]*\)".*/\1/p') && curl -fsSL -o goovie.apk "https://github.com/G00VIE/Goovie/releases/latest/download/goovie_${VER}_linux_amd64.apk" && sudo apk add --allow-untrusted ./goovie.apk
```

*(Direct `.deb` / `.rpm` / `.tar.gz` downloads for `amd64` and `arm64` are also attached to every [GitHub Release](https://github.com/G00VIE/Goovie/releases/latest).)*

### Python & Go

```bash
# PyPI via pipx (isolated CLI install — works on Linux, macOS & Windows)
pipx install goovie

# Run instantly via uv without installing permanently
uvx goovie

# Standard pip install
pip install goovie
```

*(Want to build with Go? See [Building from Source](#building-from-source) below.)*

### Updating Goovie

Goovie gently checks for updates at most once every 24 hours (toggle with `[v]` in Setup & Health) and never interrupts playback. Run:

```bash
goovie --update
```

Standalone installs auto-update with SHA256 verification; package-manager installs print the exact 1-line upgrade command for `dnf`, `apt`, `brew`, `pipx`, `scoop`, `yay`, or `flatpak`.

---

## Highlights

- **Pure Go BitTorrent Engine** (`anacrolix/torrent`) — instant sequential streaming, persistent cache (`~/.goovie/torrent_cache/`), configurable buffer (150 MB – 1 GB) & LRU disk limit (`[l]`).
- **Live Filtering & Sorting** — press `/` to filter any movie/show/episode/torrent list live, and `[t]` to sort by Seeders, Size ↑, Size ↓, or HEVC First.
- **Multi-Show History Shelf & Trending** — keeps your last 15 watched shows/movies in `~/.goovie/history.json` (`[h]` to jump back in) and lets you press `[Tab]` on Search to browse Trending Movies, TV Shows, and Anime.
- **Netflix-Style Skip Intro / Outro** — AniSkip API timestamps + embedded chapters + `+85s` smart jump (`[s]`) with instant undo (`[u]` / `[Backspace]`).
- **Zero-Setup Anime & K-Drama** — pure Go AniList/Kitsu/Anikoto scrapers + headless Rod engine for Asian dramas.
- **Wayland/Hyprland Ready** — auto-applies safe `mpv` flags on Linux Wayland (`[w]` toggle) to avoid fullscreen blanking & background cache stalls.
- **1-Click Setup Dashboard (`[s]`)** — auto-installs `mpv`, Prowlarr, and top indexers on Windows, plus checks system health across platforms.

---

## Controls & Keybindings

<details>
<summary><b>Terminal UI Controls</b> (click to expand)</summary>

| Keybinding | Action |
| :--- | :--- |
| `←` / `→` (or `h` / `l`) | Switch categories (Movies, TV Shows, Anime) |
| `↑` / `↓` (or `j` / `k`) | Navigate list items and search results |
| `[Enter]` | Confirm selection / Play stream / Dismiss error |
| `[c]` / `[C]` | **Resume Playback** (Home & Mode Select) • Cycle download cache buffer (Setup) |
| `[h]` / `[H]` | Open **Watch History Shelf** (resume or remove up to 15 recent titles) |
| `[Tab]` | Browse **Trending** Movies, TV Shows, or Anime directly from Search |
| `[d]` / `[D]` | **Dismiss Continue Watching** banner |
| `[s]` | Open **System Setup & Health** dashboard |
| `[k]` / `[K]` | Toggle **Skip Intro Mode** (`Prompt` ➔ `Auto` ➔ `Off`) in Setup |
| `[r]` / `[R]` | Toggle **Auto-Resume** in Setup |
| `[v]` / `[V]` | Toggle **Update Notifications** in Setup |
| `[l]` / `[L]` | Cycle **Disk Cache Limit** (`10 GB` ➔ `5 GB` ➔ `2 GB` ➔ `Clear on Exit`) in Setup |
| `[w]` / `[W]` | Toggle **Wayland/Hyprland Fix** (Linux) in Setup |
| `[x]` / `[X]` | **Clear Persistent Torrent Cache** in Setup |
| `/` | Live text filter across movies, shows, episodes, and torrents |
| `[t]` / `[T]` | Cycle torrent sort (`Seeders ↓` ➔ `Size ↑` ➔ `Size ↓` ➔ `HEVC First`) |
| `0` - `9` | Instant episode jump (type `12` to jump to Episode 12) |
| `[Backspace]` / `[Esc]` | Clear filter, go back, or cancel loading (`[Esc]` on Home exits) |
| `[q]` / `[Ctrl+C]` | Exit cleanly |

</details>

<details>
<summary><b>In-Player (MPV) Video Controls</b> (click to expand)</summary>

| Keybinding | Action |
| :--- | :--- |
| `[S]` / `[s]` | **Skip Intro / Outro** (or smart +85s jump fallback) |
| `[U]` / `[Backspace]` | **Instant Undo** jump |
| `[I]` / `[i]` | Toggle **Live Stream Info & Cache HUD** |
| `[Space]` | Pause / Resume playback |
| `[q]` | Quit player (auto-saves exact resume timestamp) |

</details>

---

## System Requirements

| Media Category | Backend Engine | Requirements | Status |
| :--- | :--- | :--- | :--- |
| **Anime** | Pure Go + Anikoto + AniList | `mpv` | Ready out of the box |
| **K-Drama / Asian Media** | Rod Headless Browser | `mpv` + Edge / Chrome | Ready on Windows (Edge built-in) |
| **Western Movies & Shows** | Prowlarr + Pure Go BitTorrent | `mpv` + Prowlarr | Press `[ 1 ]` in setup to auto-install |

---

<details>
<summary><b>Windows 1-Click First-Run Setup</b> (click to expand)</summary>

1. Install via Scoop or PowerShell above (or grab `goovie.exe` from [Releases](https://github.com/G00VIE/Goovie/releases/latest)).
2. Run `goovie` in Windows Terminal / PowerShell.
3. On first launch, press **`1`** to auto-install `mpv` and `Prowlarr` via `winget`, pre-seed auth config, and inject top public indexers.

</details>

<details>
<summary><b>Architecture & Data Flow</b> (click to expand)</summary>

```mermaid
flowchart TD
    subgraph UI ["Terminal User Interface"]
        CLI["Goovie TUI<br/><i>(Bubble Tea & Lip Gloss)</i>"]
    end

    subgraph Scrapers ["Discovery & Scraper Backends"]
        Anime["AniList / Kitsu / Anikoto<br/><i>(Pure Go Scrapers)</i>"]
        Drama["Rod Headless Engine<br/><i>(Edge / Chrome Automation)</i>"]
        Western["Prowlarr REST API<br/><i>(Torrent Search & Proxying)</i>"]
    end

    subgraph Core ["Streaming Core"]
        Proxy["Local HLS VibeProxy<br/><i>(Decrypts & streams m3u8 playlists)</i>"]
        Engine["Pure Go BitTorrent Engine<br/><i>(anacrolix/torrent)</i>"]
        DiskCache[("Persistent Cache Buffer<br/><i>~/.goovie/torrent_cache</i>")]
        Readahead["Dynamic Readahead<br/><i>(150MB - 1GB buffer)</i>"]
    end

    subgraph Playback ["Media Player"]
        MPV["MPV Video Player"]
        Lua["goovie_skip.lua<br/><i>(Netflix Skip & Live HUD)</i>"]
    end

    CLI -->|Anime Queries| Anime
    CLI -->|Drama Queries| Drama
    CLI -->|Western Movies & Shows| Western

    Anime --> Proxy
    Drama --> Proxy
    Western --> Engine

    Engine <--> DiskCache
    Engine --- Readahead
    Proxy --> MPV
    Readahead -->|127.0.0.1:port/stream| MPV
    Lua -.->|OSD Prompts & Auto-Skip| MPV
```

```mermaid
flowchart LR
    Start["Launch Episode"] --> Check{"Metadata Source"}
    Check -->|"AniSkip API"| AniSkip["Exact OP/ED Timestamps"]
    Check -->|"MKV/MP4 Headers"| Chapters["Named Chapters<br/><i>(Intro, Opening, Credits)</i>"]
    Check -->|"No Metadata"| Heuristics{"Chapter Heuristic<br/><i>(40-100s in first 5m)</i>"}

    Heuristics -->|Matched| AutoTag["Tag Chapter 2 as Intro"]
    Heuristics -->|None| Fallback["Manual Smart Jump<br/><i>(+85s default)</i>"]

    AniSkip --> Prompt["[ S ] Skip Intro ⏩"]
    Chapters --> Prompt
    AutoTag --> Prompt
    Fallback --> Prompt

    Prompt -->|Press S| Skip["Seek to Intro End"]
    Skip -->|Accidental Skip?| Undo["Press [ U ] or [ Backspace ]<br/><b>Instant Undo to Previous Pos</b>"]
```

1. **Resolution & Search**: Queries Cinemeta, TVMaze, and AniList for metadata, then dispatches concurrent searches across Prowlarr or direct scrapers.
2. **Sequential Piece Prioritization**: Pieces are prioritized sequentially to allow immediate streaming without waiting for full torrent downloads.
3. **Local HTTP Range Server**: Streams content directly into MPV over `127.0.0.1:0` with HTTP byte-range support for seeking.
4. **Cache & Resource Management**: Downloaded chunks are preserved in persistent cache (`~/.goovie/torrent_cache/`) for instant re-watching or continuation, while network sockets and ephemeral streams are cleanly closed.

</details>

---

## Manual Installation

### 1. Video Player (`mpv`)
- **Windows**: `winget install shinchiro.mpv` or `choco install mpv`
- **macOS**: `brew install mpv`
- **Linux**: `sudo apt install mpv` or `sudo pacman -S mpv`

### 2. Torrent Indexer (`Prowlarr`)
- **Windows**: Run `winget install TeamProwlarr.Prowlarr`, or use the built-in installer (`[ 1 ]`).
- **macOS**: `brew install --cask prowlarr`
- **Docker**:
  ```bash
  docker run -d \
    --name=prowlarr \
    -p 9696:9696 \
    -v /path/to/data:/config \
    --restart unless-stopped \
    lscr.io/linuxserver/prowlarr:latest
  ```

### 3. FlareSolverr (Optional Cloudflare Bypass)
If indexers require Cloudflare challenge resolution:
```bash
docker run -d \
  --name=flaresolverr \
  -p 8191:8191 \
  -e LOG_LEVEL=info \
  --restart unless-stopped \
  ghcr.io/flaresolverr/flaresolverr:latest
```

---

## Building from Source

Prerequisites: [Go 1.25+](https://golang.org/dl/)

```bash
# Clone the repository
git clone https://github.com/G00VIE/Goovie.git
cd Goovie

# Build executable
go build -o goovie ./cmd/goovie

# Run
./goovie
```

---

## Acknowledgements

- [ani-cli](https://github.com/pystardust/ani-cli) - Terminal streaming inspiration.
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) & [Lip Gloss](https://github.com/charmbracelet/lipgloss) - Beautiful, expressive terminal aesthetics.
- [anacrolix/torrent](https://github.com/anacrolix/torrent) - Full-featured pure Go BitTorrent client implementation.
- [go-rod/rod](https://github.com/go-rod/rod) - DevTools-driven browser automation for zero-hassle drama scraping.
- [MPV](https://mpv.io/) - Media player engine.
- [Prowlarr](https://prowlarr.com/) - Indexer aggregation proxy.

---

<p align="center">
  <i>Crafted with Go. Grab your popcorn and enjoy the show!</i>
</p>

