package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"bubble-stream/internal/assets"
	"bubble-stream/internal/bittorrent"
	"bubble-stream/internal/config"
	"bubble-stream/internal/player"
	"bubble-stream/internal/sysutil"
	"bubble-stream/internal/tui"
	"bubble-stream/internal/updater"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/common-nighthawk/go-figure"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func formatVersion() string {
	return fmt.Sprintf("goovie %s (commit %s, built %s)", version, commit, date)
}

func formatHelp() string {
	return fmt.Sprintf(`%s

Pure Go terminal streaming suite for Movies, TV Shows, Anime, and K-Drama.

Usage:
  goovie [flags]

Flags:
  -v, --version    Print version information and exit
  --update         Check for a newer release and guide/install update
  -h, --help       Show this help message and exit

Config & Cache:
  ~/.goovie/config.json        Persistent settings
  ~/.goovie/torrent_cache/     Persistent BitTorrent chunk cache
`, formatVersion())
}

// handleCLIArgs handles non-interactive CLI flags and reports whether main should exit immediately.
func handleCLIArgs(args []string) (output string, exitCode int, handled bool) {
	for _, arg := range args {
		switch arg {
		case "-v", "--version", "version":
			return formatVersion() + "\n", 0, true
		case "--update", "update":
			config.InitConfig()
			if err := updater.RunInteractiveUpdate(version, os.Stdin, os.Stdout); err != nil {
				return fmt.Sprintf("Update failed: %v\n", err), 1, true
			}
			return "", 0, true
		case "-h", "--help", "help":
			return formatHelp(), 0, true
		default:
			if strings.HasPrefix(arg, "-") {
				return fmt.Sprintf("unknown flag: %s\n\n%s", arg, formatHelp()), 2, true
			}
		}
	}
	return "", 0, false
}

func main() {
	if out, code, handled := handleCLIArgs(os.Args[1:]); handled {
		if code != 0 {
			fmt.Fprint(os.Stderr, out)
		} else {
			fmt.Fprint(os.Stdout, out)
		}
		os.Exit(code)
	}

	tui.SetAppVersion(version)
	sysutil.PurgeAllTempData()

	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			player.KillActivePlayer()
			bittorrent.CloseGlobalEngine()
			player.CloseProxy()
			sysutil.StopFlareSolverr()
			_ = config.PruneTorrentCache(config.GetCacheLimitGB(), "")
			sysutil.PurgeAllTempData()
		})
	}
	defer cleanup()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		cleanup()
		os.Exit(0)
	}()

	player.InitProxy()
	ti := textinput.New()
	ti.Placeholder = "Search query..."
	ti.Focus()

	imgMovies, errM := tui.LoadPNG("logos/deadpool.png")
	if errM != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to load deadpool.png: %v\n", errM)
	}
	imgTVShows, errT := tui.LoadPNG("logos/hisenberg.png")
	if errT != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to load hisenberg.png: %v\n", errT)
	}
	imgAnime, errA := tui.LoadPNG("logos/itadori.png")
	if errA != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to load itadori.png: %v\n", errA)
	}

	commonWidths := []int{18, 22, 26, 30, 40, 50, 60}

	var cachedTitleLines []string
	if fANSI, errANSI := assets.EmbeddedFiles.Open("font/ANSI Compact.flf"); errANSI == nil {
		cachedTitleLines = strings.Split(figure.NewFigureWithFont("SELECT GENRE", fANSI, true).String(), "\n")
		fANSI.Close()
	} else {
		cachedTitleLines = strings.Split(figure.NewFigure("SELECT GENRE", "rowancap", true).String(), "\n")
	}
	var sb strings.Builder
	for _, line := range cachedTitleLines {
		if strings.TrimRight(line, " \t") != "" {
			sb.WriteString(line + "\n")
		}
	}
	cachedTitle := tui.TitleStyle.Render(sb.String())

	cachedFrontTitleLines := strings.Split(figure.NewFigure("GOOVIE", "graffiti", true).String(), "\n")
	var sbFront strings.Builder
	for _, line := range cachedFrontTitleLines {
		if strings.TrimRight(line, " \t") != "" {
			sbFront.WriteString(line + "\n")
		}
	}
	cachedFrontTitle := tui.TitleStyle.Render(sbFront.String())

	cacheMovies := tui.PreRenderCache(imgMovies, commonWidths)
	cacheTV := tui.PreRenderCache(imgTVShows, commonWidths)
	cacheAnime := tui.PreRenderCache(imgAnime, commonWidths)

	setupTi := textinput.New()
	setupTi.Placeholder = "Paste API Key here..."

	s := spinner.New()
	s.Spinner = spinner.Spinner{
		Frames: []string{
			"⠄                       ",
			"⠤                       ",
			"⠴                       ",
			"⠼                       ",
			"⠼⠁                      ",
			"⠼⠉                      ",
			"⠼⠙                      ",
			"⠼⠹                      ",
			"⠼⠹⠄                     ",
			"⠼⠹⠤                     ",
			"⠼⠹⠴                     ",
			"⠼⠹⠼                     ",
			"⠼⠹⠼⠁                    ",
			"⠼⠹⠼⠉                    ",
			"⠼⠹⠼⠙                    ",
			"⠼⠹⠼⠹                    ",
			"⠼⠹⠼⠹⠄                   ",
			"⠸⠹⠼⠹⠤                   ",
			"⠘⠹⠼⠹⠴                   ",
			"⠈⠹⠼⠹⠼                   ",
			" ⠹⠼⠹⠼⠁                  ",
			" ⠸⠼⠹⠼⠉                  ",
			" ⠰⠼⠹⠼⠙                  ",
			" ⠠⠼⠹⠼⠹                  ",
			"  ⠼⠹⠼⠹⠄                 ",
			"  ⠸⠹⠼⠹⠤                 ",
			"  ⠘⠹⠼⠹⠴                 ",
			"  ⠈⠹⠼⠹⠼                 ",
			"   ⠹⠼⠹⠼⠁                ",
			"   ⠸⠼⠹⠼⠉                ",
			"   ⠰⠼⠹⠼⠙                ",
			"   ⠠⠼⠹⠼⠹                ",
			"    ⠼⠹⠼⠹⠄               ",
			"    ⠸⠹⠼⠹⠤               ",
			"    ⠘⠹⠼⠹⠴               ",
			"    ⠈⠹⠼⠹⠼               ",
			"     ⠹⠼⠹⠼⠁              ",
			"     ⠸⠼⠹⠼⠉              ",
			"     ⠰⠼⠹⠼⠙              ",
			"     ⠠⠼⠹⠼⠹              ",
			"      ⠼⠹⠼⠹⠄             ",
			"      ⠸⠹⠼⠹⠤             ",
			"      ⠘⠹⠼⠹⠴             ",
			"      ⠈⠹⠼⠹⠼             ",
			"       ⠹⠼⠹⠼⠁            ",
			"       ⠸⠼⠹⠼⠉            ",
			"       ⠰⠼⠹⠼⠙            ",
			"       ⠠⠼⠹⠼⠹            ",
			"        ⠼⠹⠼⠹⠄           ",
			"        ⠸⠹⠼⠹⠤           ",
			"        ⠘⠹⠼⠹⠴           ",
			"        ⠈⠹⠼⠹⠼           ",
			"         ⠹⠼⠹⠼⠁          ",
			"         ⠸⠼⠹⠼⠉          ",
			"         ⠰⠼⠹⠼⠙          ",
			"         ⠠⠼⠹⠼⠹          ",
			"          ⠼⠹⠼⠹⠄         ",
			"          ⠸⠹⠼⠹⠤         ",
			"          ⠘⠹⠼⠹⠴         ",
			"          ⠈⠹⠼⠹⠼         ",
			"           ⠹⠼⠹⠼⠁        ",
			"           ⠸⠼⠹⠼⠉        ",
			"           ⠰⠼⠹⠼⠙        ",
			"           ⠠⠼⠹⠼⠹        ",
			"            ⠼⠹⠼⠹⠄       ",
			"            ⠸⠹⠼⠹⠤       ",
			"            ⠘⠹⠼⠹⠴       ",
			"            ⠈⠹⠼⠹⠼       ",
			"             ⠹⠼⠹⠼⠁      ",
			"             ⠸⠼⠹⠼⠉      ",
			"             ⠰⠼⠹⠼⠙      ",
			"             ⠠⠼⠹⠼⠹      ",
			"              ⠼⠹⠼⠹⠄     ",
			"              ⠸⠹⠼⠹⠤     ",
			"              ⠘⠹⠼⠹⠴     ",
			"              ⠈⠹⠼⠹⠼     ",
			"               ⠹⠼⠹⠼⠁    ",
			"               ⠸⠼⠹⠼⠉    ",
			"               ⠰⠼⠹⠼⠙    ",
			"               ⠠⠼⠹⠼⠹    ",
			"                ⠼⠹⠼⠹⠄   ",
			"                ⠸⠹⠼⠹⠤   ",
			"                ⠘⠹⠼⠹⠴   ",
			"                ⠈⠹⠼⠹⠼   ",
			"                 ⠹⠼⠹⠼⠁  ",
			"                 ⠸⠼⠹⠼⠉  ",
			"                 ⠰⠼⠹⠼⠙  ",
			"                 ⠠⠼⠹⠼⠹  ",
			"                  ⠼⠹⠼⠹⠄ ",
			"                  ⠸⠹⠼⠹⠤ ",
			"                  ⠘⠹⠼⠹⠴ ",
			"                  ⠈⠹⠼⠹⠼ ",
			"                   ⠹⠼⠹⠼⠁",
			"                   ⠸⠼⠹⠼⠉",
			"                   ⠰⠼⠹⠼⠙",
			"                   ⠠⠼⠹⠼⠹",
			"                    ⠼⠹⠼⠹",
			"                    ⠸⠹⠼⠹",
			"                    ⠘⠹⠼⠹",
			"                    ⠈⠹⠼⠹",
			"                     ⠹⠼⠹",
			"                     ⠸⠼⠹",
			"                     ⠰⠼⠹",
			"                     ⠠⠼⠹",
			"                      ⠼⠹",
			"                      ⠸⠹",
			"                      ⠘⠹",
			"                      ⠈⠹",
			"                       ⠹",
			"                       ⠸",
			"                       ⠰",
			"                       ⠠",
		},
		FPS: time.Second / 15,
	}
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("99"))

	m := tui.NewModel(ti, setupTi, s, imgMovies, imgTVShows, imgAnime, cachedTitle, cachedFrontTitle, cacheMovies, cacheTV, cacheAnime)

	p := tea.NewProgram(m, tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Runtime structural panic: %v\n", err)
		cleanup()
		os.Exit(1)
	}
}
