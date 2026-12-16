package tui

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"bubble-stream/internal/assets"
	"bubble-stream/internal/config"
	"bubble-stream/internal/prowlarr"
	"github.com/charmbracelet/lipgloss"
	"github.com/disintegration/imaging"
)

var (
	TitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("99")).
			Align(lipgloss.Left)

	cardStyle = lipgloss.NewStyle().
			Align(lipgloss.Center)

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("9")).
			Align(lipgloss.Center)

	selectedRowStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("255")).
				Foreground(lipgloss.Color("16")).
				Bold(true)

	footerHintStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))
)

func LoadPNG(filename string) (image.Image, error) {
	f, err := assets.EmbeddedFiles.Open(filename)
	if err == nil {
		defer f.Close()
		return png.Decode(f)
	}
	return nil, err
}

func truncateRunes(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	runes := []rune(s)
	if maxWidth <= 3 {
		if len(runes) > maxWidth {
			return string(runes[:maxWidth])
		}
		return s
	}
	var sb strings.Builder
	for _, r := range runes {
		cand := sb.String() + string(r)
		if lipgloss.Width(cand) > maxWidth-3 {
			break
		}
		sb.WriteRune(r)
	}
	return sb.String() + "..."
}

func padRightVisual(s string, targetWidth int) string {
	truncated := truncateRunes(s, targetWidth)
	w := lipgloss.Width(truncated)
	if w < targetWidth {
		return truncated + strings.Repeat(" ", targetWidth-w)
	}
	return truncated
}

func renderBoxHeader(rawTitle string, counter string) string {
	spacedTitle := strings.Join(strings.Split(rawTitle, ""), " ")
	visibleTitleLen := lipgloss.Width(spacedTitle) + 2

	innerWidth := visibleTitleLen + 4
	if innerWidth < 36 {
		innerWidth = 36
	}
	leftPad := (innerWidth - visibleTitleLen) / 2
	if leftPad < 1 {
		leftPad = 1
	}
	rightPad := innerWidth - visibleTitleLen - leftPad
	if rightPad < 0 {
		rightPad = 0
	}

	paddedTitle := strings.Repeat(" ", leftPad) + spacedTitle + " _" + strings.Repeat(" ", rightPad)
	topBorder := "    ┌" + strings.Repeat("─", innerWidth) + "┐"
	headerText := fmt.Sprintf("    │%s│%s", paddedTitle, counter)
	bottomBorder := "    └" + strings.Repeat("─", innerWidth) + "┘"
	return fmt.Sprintf("\n%s\n%s\n%s\n\n", topBorder, headerText, bottomBorder)
}

func renderFilterBar(m Model) string {
	if m.filterActive {
		return "    " + lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true).Render("Filter: ") + m.filterInput.View() + footerHintStyle.Render("  ([Enter] apply • [Esc] clear)") + "\n"
	}
	if m.filterText != "" {
		return "    " + lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Bold(true).Render(fmt.Sprintf("Filter: %q", m.filterText)) + footerHintStyle.Render("  ([/] edit • [Esc] clear)") + "\n"
	}
	return ""
}

func renderDatabaseMatchCamera(title string, items [][2]string, cursor int, searchStr string) string {
	maxNameLen := 0
	for _, item := range items {
		l := lipgloss.Width(item[0])
		if l > maxNameLen {
			maxNameLen = l
		}
	}
	if maxNameLen > 45 {
		maxNameLen = 45
	}
	if maxNameLen < 20 {
		maxNameLen = 20
	}
	maxNameLen += 6

	rawTitle := strings.ToUpper(title) + ":"
	if searchStr != "" {
		rawTitle += " " + searchStr
	}
	spacedTitle := strings.Join(strings.Split(rawTitle, ""), " ") + " _"
	visibleTitleLen := lipgloss.Width(spacedTitle)

	innerWidth := 8 + maxNameLen
	if innerWidth < visibleTitleLen+2 {
		innerWidth = visibleTitleLen + 2
		maxNameLen = innerWidth - 8
	}

	leftTitlePad := innerWidth - visibleTitleLen
	if leftTitlePad < 1 {
		leftTitlePad = 1
	}
	paddedTitle := " " + spacedTitle + strings.Repeat(" ", leftTitlePad-1)

	curDisplay := 0
	if len(items) > 0 {
		curDisplay = cursor + 1
	}
	rightStrPlain := fmt.Sprintf("  %d / %d  ", curDisplay, len(items))
	rightWidth := lipgloss.Width(rightStrPlain)

	topBorder := "    ┌" + strings.Repeat("─", innerWidth) + "┬" + strings.Repeat("─", rightWidth) + "┐"
	headerText := fmt.Sprintf("    │%s│%s│", paddedTitle, rightStrPlain)
	bottomBorder := "    └" + strings.Repeat("─", innerWidth) + "┴" + strings.Repeat("─", rightWidth) + "┘"

	s := fmt.Sprintf("\n%s\n%s\n%s\n\n", topBorder, headerText, bottomBorder)

	const maxLocalItems = 10
	start := cursor - (maxLocalItems / 2)
	if start < 0 {
		start = 0
	}
	end := start + maxLocalItems
	if end > len(items) {
		end = len(items)
		start = end - maxLocalItems
		if start < 0 {
			start = 0
		}
	}

	for i := start; i < end; i++ {
		isTarget := (i == cursor)
		name := padRightVisual(items[i][0], maxNameLen)
		details := items[i][1]
		displayRow := fmt.Sprintf("%2d  %s   │   %s", i+1, name, details)

		if isTarget {
			s += "  " + selectedRowStyle.Render("  ● "+displayRow+"  ") + "\n"
		} else {
			s += fmt.Sprintf("      %s\n", displayRow)
		}
	}
	s += "\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [/] Filter • [0-9] Jump • [Enter] Choose • [Backspace/Esc] Back") + "\n"
	return s
}

var brailleMatrix = [4][2]int{
	{0x01, 0x08},
	{0x02, 0x10},
	{0x04, 0x20},
	{0x40, 0x80},
}

func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	return 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8)
}

func renderImageToLines(img image.Image, wCells int, selected bool) []string {
	if img == nil {
		lines := make([]string, 10)
		for i := range lines {
			lines[i] = strings.Repeat(" ", wCells)
		}
		return lines
	}

	bounds := img.Bounds()
	imgWidth := bounds.Dx()
	imgHeight := bounds.Dy()
	if imgWidth == 0 || imgHeight == 0 {
		lines := make([]string, 10)
		for i := range lines {
			lines[i] = strings.Repeat(" ", wCells)
		}
		return lines
	}

	aspect := float64(imgHeight) / float64(imgWidth)

	pixelWidth := wCells * 2
	pixelHeight := int(float64(wCells) * aspect * 2)
	pixelHeight = pixelHeight - (pixelHeight % 4)
	if pixelHeight < 4 {
		pixelHeight = 4
	}

	hCells := pixelHeight / 4

	dst := imaging.Resize(img, pixelWidth, pixelHeight, imaging.Lanczos)

	lines := make([]string, hCells)
	factor := 1.0
	if !selected {
		factor = 0.4
	}

	for y := 0; y < pixelHeight; y += 4 {
		var row strings.Builder
		for x := 0; x < pixelWidth; x += 2 {
			var brailleVal int
			var rSum, gSum, bSum, count float64

			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 2; dx++ {
					c := dst.At(x+dx, y+dy)
					_, _, _, a := c.RGBA()

					if a == 0 {
						continue
					}

					lum := luminance(c)

					if lum > 50.0 {
						brailleVal += brailleMatrix[dy][dx]

						r, g, b, _ := c.RGBA()
						rSum += float64(r >> 8)
						gSum += float64(g >> 8)
						bSum += float64(b >> 8)
						count++
					}
				}
			}

			brailleChar := string(rune(0x2800 + brailleVal))

			if count > 0 {
				rawR := (rSum / count) * factor * 1.2
				rawG := (gSum / count) * factor * 1.2
				rawB := (bSum / count) * factor * 1.2

				if rawR > 255 {
					rawR = 255
				}
				if rawG > 255 {
					rawG = 255
				}
				if rawB > 255 {
					rawB = 255
				}

				avgR := uint8(rawR)
				avgG := uint8(rawG)
				avgB := uint8(rawB)

				fmt.Fprintf(&row, "\x1b[38;2;%d;%d;%dm%s", avgR, avgG, avgB, brailleChar)
			} else if brailleVal > 0 {
				row.WriteString(brailleChar)
			} else {
				row.WriteString(" ")
			}
		}
		row.WriteString("\x1b[0m")
		lines[y/4] = row.String()
	}

	return lines
}

func getStyledLabel(label string, wCells int, selected bool, r, g, b int) string {
	colorHex := fmt.Sprintf("#%02x%02x%02x", r, g, b)

	style := lipgloss.NewStyle().
		Width(wCells).
		Align(lipgloss.Center)

	if selected {
		style = style.Background(lipgloss.Color(colorHex)).Foreground(lipgloss.Color("#000000"))
	} else {
		style = style.Foreground(lipgloss.Color(colorHex))
	}

	return style.Render(label)
}

func centerStr(s string, w int) string {
	if w <= len(s) {
		return s
	}
	pad := (w - len(s)) / 2
	return strings.Repeat(" ", pad) + s
}

func renderMenuCamera(items []string, cursor int, termHeight int, title string) string {
	s := fmt.Sprintf("\n  %s\n\n", title)
	maxGlobalRows := termHeight - 8
	if maxGlobalRows < 5 {
		maxGlobalRows = 5
	}

	start := cursor - (maxGlobalRows / 2)
	if start < 0 {
		start = 0
	}
	end := start + maxGlobalRows
	if end > len(items) {
		end = len(items)
		start = end - maxGlobalRows
		if start < 0 {
			start = 0
		}
	}

	for i := start; i < end; i++ {
		if i == cursor {
			s += "  " + selectedRowStyle.Render(" > "+items[i]+" ") + "\n"
		} else {
			s += fmt.Sprintf("    %s\n", items[i])
		}
	}
	s += "\n  " + footerHintStyle.Render("[↑/↓ or j/k] Select • [Enter] Continue • [Backspace/Esc] Back") + "\n"
	return s
}

func renderImageToBlock(img image.Image, wCells int, selected bool) string {
	lines := renderImageToLines(img, wCells, selected)
	return strings.Join(lines, "\n")
}

func PreRenderCache(img image.Image, widths []int) map[int]map[bool]string {
	cache := make(map[int]map[bool]string)
	for _, w := range widths {
		cache[w] = map[bool]string{
			true:  renderImageToBlock(img, w, true),
			false: renderImageToBlock(img, w, false),
		}
	}
	return cache
}

var pctRegex = regexp.MustCompile(`(\d{1,3})%`)

func parsePercentage(s string) int {
	match := pctRegex.FindStringSubmatch(s)
	if len(match) > 1 {
		if val, err := strconv.Atoi(match[1]); err == nil && val >= 0 && val <= 100 {
			return val
		}
	}
	return -1
}

func renderProgressBar(pct int, barWidth int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	innerWidth := barWidth - 7
	if innerWidth < 8 {
		innerWidth = 8
	}
	filled := (pct * innerWidth) / 100
	empty := innerWidth - filled

	filledStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)
	emptyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	pctStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Bold(true)

	filledStr := strings.Repeat("█", filled)
	emptyStr := strings.Repeat("░", empty)

	return fmt.Sprintf("[%s%s] %s", filledStyle.Render(filledStr), emptyStyle.Render(emptyStr), pctStyle.Render(fmt.Sprintf("%3d%%", pct)))
}

func getResumeStateForView(m Model) *config.ResumeState {
	if m.resumeLoaded {
		return m.cachedResume
	}
	if rs, err := config.LoadResumeState(); err == nil && rs != nil && rs.Title != "" && rs.Target != "" {
		return rs
	}
	return nil
}

func renderSystemHealthCheck(m Model) string {
	width := m.terminalWidth
	if width == 0 {
		width = 80
	}
	termHeight := m.terminalHeight
	if termHeight == 0 {
		termHeight = 24
	}

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99"))
	okBadge := lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render("[✓ INSTALLED]")
	runningBadge := lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render("[✓ RUNNING  ]")
	builtinBadge := lipgloss.NewStyle().Foreground(lipgloss.Color("14")).Bold(true).Render("[✓ BUILT-IN ]")
	missingBadge := lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true).Render("[✗ NOT FOUND]")
	optionalBadge := lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true).Render("[- OPTIONAL ]")
	warnStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	subStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	actionStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("120")).Bold(true)
	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Bold(true)

	var mpvRow string
	if m.health.HasMPV {
		mpvRow = fmt.Sprintf("  %s  MPV Video Player", okBadge)
	} else {
		mpvRow = fmt.Sprintf("  %s  MPV Video Player\n      %s", missingBadge, warnStyle.Render("↳ Video player missing (playback window cannot open)"))
	}

	var prowlarrRow string
	if m.health.HasProwlarr {
		prowlarrRow = fmt.Sprintf("  %s  Prowlarr Torrent Indexer (%s)", runningBadge, m.health.ProwlarrURL)
	} else {
		prowlarrRow = fmt.Sprintf("  %s  Prowlarr Torrent Indexer\n      %s", missingBadge, warnStyle.Render("↳ Western Media is a NO GO (Movies & TV shows disabled)"))
	}

	var flareRow string
	if m.health.HasFlareSolverr {
		flareRow = fmt.Sprintf("  %s  FlareSolverr Proxy (%s)", runningBadge, m.health.FlareSolverrURL)
	} else {
		flareRow = fmt.Sprintf("  %s  FlareSolverr Proxy\n      %s", optionalBadge, dimStyle.Render("↳ Cloudflare bypass idle (auto-starts on install)"))
	}

	var browserRow string
	if m.health.HasBrowser {
		browserRow = fmt.Sprintf("  %s  Browser Engine (Rod / Edge / Chrome for K-Drama)", okBadge)
	} else {
		browserRow = fmt.Sprintf("  %s  Browser Engine (Edge / Chrome)\n      %s", missingBadge, warnStyle.Render("↳ K-Drama disabled (Anime only)"))
	}

	animeRow := fmt.Sprintf("  %s  Pure Go Anime Scraper (AniList / Kitsu / Anikoto)", builtinBadge)

	var summaryText string
	if m.health.AllReady() {
		summaryText = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render("  ✓ All components installed! Full access to Movies, TV Shows, Anime & K-Drama.")
	} else {
		var limitations []string
		if !m.health.HasProwlarr {
			limitations = append(limitations, "• Western Media is a NO GO (Prowlarr missing)")
		}
		if !m.health.HasBrowser {
			limitations = append(limitations, "• K-Drama disabled (Anime only)")
		}
		if !m.health.HasMPV {
			limitations = append(limitations, "• Video playback disabled (MPV missing)")
		}
		summaryText = warnStyle.Render("  Current Limitations:\n  " + strings.Join(limitations, "\n  "))
	}

	var opt2Text string
	switch {
	case m.health.AllReady():
		opt2Text = "Continue to Goovie (Full Access)"
	case m.health.CanWatchWesternMedia() && m.health.CanWatchAnime() && !m.health.HasBrowser:
		opt2Text = "Continue to Goovie (Watch Movies, TV Shows & Anime)"
	case m.health.HasBrowser && m.health.CanWatchAnime() && !m.health.HasProwlarr:
		opt2Text = "Continue to Goovie (Watch Anime + K-Drama)"
	default:
		opt2Text = "Continue to Goovie (Watch Anime Only)"
	}

	actions := fmt.Sprintf(
		"  %s %s\n  %s %s\n  %s %s",
		keyStyle.Render("[ 1 ]"), actionStyle.Render("Auto-install everything (MPV + Prowlarr + FlareSolverr + Top Indexers)"),
		keyStyle.Render("[ 2 ]"), subStyle.Render(opt2Text),
		keyStyle.Render("[ q ]"), dimStyle.Render("Quit"),
	)

	activeCache := config.GetDownloadCacheMB()
	cacheOptionsView := fmt.Sprintf("  %s %s: ",
		keyStyle.Render("[ c ]"), actionStyle.Render("Download Cache Buffer"))
	for _, mb := range config.DownloadCacheOptions {
		label := fmt.Sprintf("%d MB", mb)
		if mb >= 1024 {
			label = "1 GB (Full Ep)"
		} else if mb == 512 {
			label = "512 MB (~32m)"
		} else if mb == 256 {
			label = "256 MB (~16m)"
		} else if mb == 150 {
			label = "150 MB (~9m)"
		}
		if mb == activeCache {
			cacheOptionsView += lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render(fmt.Sprintf("[✓ %s] ", label))
		} else {
			cacheOptionsView += dimStyle.Render(fmt.Sprintf("[ %s ] ", label))
		}
	}

	skipMode := config.SkipIntroMode
	if skipMode == "" {
		skipMode = "prompt"
	}
	skipOptionsView := fmt.Sprintf("  %s %s: ",
		keyStyle.Render("[ k ]"), actionStyle.Render("Skip Intro/Outro     "))
	for _, mode := range config.SkipIntroOptions {
		label := mode
		if mode == "prompt" {
			label = "Netflix Prompt"
		} else if mode == "auto" {
			label = "Auto-Skip"
		} else if mode == "off" {
			label = "Off"
		}
		if mode == skipMode {
			skipOptionsView += lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render(fmt.Sprintf("[✓ %s] ", label))
		} else {
			skipOptionsView += dimStyle.Render(fmt.Sprintf("[ %s ] ", label))
		}
	}

	resumeView := fmt.Sprintf("  %s %s: ",
		keyStyle.Render("[ r ]"), actionStyle.Render("Auto-Resume Playback "))
	if config.AutoResume {
		resumeView += lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render("[✓ Enabled] ") + dimStyle.Render("[ Disabled ]")
	} else {
		resumeView += dimStyle.Render("[ Enabled ] ") + lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true).Render("[✓ Disabled]")
	}

	activeLimit := config.GetCacheLimitGB()
	limitView := fmt.Sprintf("  %s %s: ",
		keyStyle.Render("[ l ]"), actionStyle.Render("Disk Cache Limit     "))
	for _, gb := range config.CacheLimitOptions {
		label := fmt.Sprintf("%d GB", gb)
		if gb == 0 {
			label = "Clear on Exit"
		}
		if gb == activeLimit {
			limitView += lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render(fmt.Sprintf("[✓ %s] ", label))
		} else {
			limitView += dimStyle.Render(fmt.Sprintf("[ %s ] ", label))
		}
	}

	cacheSize := m.cachedCacheBytes
	if !m.cacheSizeLoaded {
		cacheSize, _ = config.GetTorrentCacheSize()
	}
	clearCacheView := fmt.Sprintf("  %s %s: %s",
		keyStyle.Render("[ x ]"), actionStyle.Render("Clear Torrent Cache  "), dimStyle.Render(fmt.Sprintf("%s cached on disk", config.FormatBytes(cacheSize))))

	rows := []string{
		titleStyle.Render("  ═══════════════════ GOOVIE SYSTEM SETUP & HEALTH ═══════════════════"),
		"",
		mpvRow,
		"",
		prowlarrRow,
		"",
		flareRow,
		"",
		browserRow,
		"",
		animeRow,
		"",
		"  ────────────────────────────────────────────────────────────────────",
		summaryText,
		"  ────────────────────────────────────────────────────────────────────",
		"",
		actions,
		"",
		"  ────────────────────────────────────────────────────────────────────",
		dimStyle.Render("  STREAM & CACHE SETTINGS (Press key to toggle):"),
		cacheOptionsView,
		skipOptionsView,
		resumeView,
		limitView,
	}

	updateToggleView := fmt.Sprintf("  %s %s: ",
		keyStyle.Render("[ v ]"), actionStyle.Render("Update Notifications "))
	if config.IsUpdateCheckEnabled() {
		updateToggleView += lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render("[✓ Enabled] ") + dimStyle.Render("[ Disabled ]")
	} else {
		updateToggleView += dimStyle.Render("[ Enabled ] ") + lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true).Render("[✓ Disabled]")
	}
	rows = append(rows, updateToggleView)

	if runtime.GOOS == "linux" {
		waylandView := fmt.Sprintf("  %s %s: ",
			keyStyle.Render("[ w ]"), actionStyle.Render("Wayland/Hyprland Fix "))
		if config.IsWaylandCompatEnabled() {
			waylandView += lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render("[✓ Enabled] ") + dimStyle.Render("[ Disabled ]")
		} else {
			waylandView += dimStyle.Render("[ Enabled ] ") + lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true).Render("[✓ Disabled]")
		}
		rows = append(rows, waylandView)
	}

	rows = append(rows, clearCacheView)
	if m.statusMessage != "" {
		rows = append(rows, "", lipgloss.NewStyle().Foreground(lipgloss.Color("120")).Bold(true).Render("  "+m.statusMessage))
	}
	rows = append(rows, "")

	content := lipgloss.JoinVertical(lipgloss.Left, rows...)

	cardLines := strings.Count(content, "\n") + 1
	vAlign := lipgloss.Center
	if cardLines >= termHeight-2 {
		vAlign = lipgloss.Top
	}

	return lipgloss.Place(width, termHeight, lipgloss.Center, vAlign, content)
}

func renderInstallingDependencies(m Model) string {
	width := m.terminalWidth
	if width == 0 {
		width = 80
	}
	termHeight := m.terminalHeight
	if termHeight == 0 {
		termHeight = 24
	}

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99"))
	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Bold(true)

	if !m.installComplete {
		spinnerView := m.loadingSpinner.View()
		progressText := lipgloss.NewStyle().Foreground(lipgloss.Color("120")).Bold(true).Render(m.installProgress)
		hintText := lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render("Please wait while dependencies are downloaded and configured...")

		pct := parsePercentage(m.installProgress)
		var barBlock string
		if pct >= 0 {
			barBlock = renderProgressBar(pct, 40)
		}

		var items []string
		items = append(items,
			titleStyle.Render("═══════════════════ 1-CLICK AUTO-INSTALLER ═══════════════════"),
			"\n",
			lipgloss.JoinHorizontal(lipgloss.Center, spinnerView, " ", progressText),
		)
		if barBlock != "" {
			items = append(items, "\n", barBlock)
		}
		items = append(items, "\n", hintText)

		content := lipgloss.JoinVertical(lipgloss.Center, items...)
		cardLines := strings.Count(content, "\n") + 1
		vAlign := lipgloss.Center
		if cardLines >= termHeight-2 {
			vAlign = lipgloss.Top
		}
		return lipgloss.Place(width, termHeight, lipgloss.Center, vAlign, content)
	}

	if m.installErr != nil {
		errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true)
		content := lipgloss.JoinVertical(lipgloss.Center,
			titleStyle.Render("═══════════════════ 1-CLICK AUTO-INSTALLER ═══════════════════"),
			"\n",
			errStyle.Render(fmt.Sprintf("⚠️ Auto-installation finished with an issue: %v", m.installErr)),
			"\n",
			lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render("Some dependencies may need to be installed manually, or try again:"),
			"\n",
			fmt.Sprintf("%s Retry Auto-Install  •  %s Continue to Goovie", keyStyle.Render("[ 1 ]"), keyStyle.Render("[ 2 / Enter ]")),
		)
		cardLines := strings.Count(content, "\n") + 1
		vAlign := lipgloss.Center
		if cardLines >= termHeight-2 {
			vAlign = lipgloss.Top
		}
		return lipgloss.Place(width, termHeight, lipgloss.Center, vAlign, content)
	}

	successStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	content := lipgloss.JoinVertical(lipgloss.Center,
		titleStyle.Render("═══════════════════ 1-CLICK AUTO-INSTALLER ═══════════════════"),
		"\n",
		successStyle.Render("✓ All dependencies installed, configured, and ready!"),
		"\n",
		lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render("MPV player is ready, and Prowlarr has been pre-configured with top indexers."),
		"\n",
		fmt.Sprintf("Press %s to launch Goovie", keyStyle.Render("[ 2 / Enter ]")),
	)
	cardLines := strings.Count(content, "\n") + 1
	vAlign := lipgloss.Center
	if cardLines >= termHeight-2 {
		vAlign = lipgloss.Top
	}
	return lipgloss.Place(width, termHeight, lipgloss.Center, vAlign, content)
}

func (m Model) View() string {
	width := m.terminalWidth
	if width == 0 {
		width = 80
	}
	termHeight := m.terminalHeight
	if termHeight == 0 {
		termHeight = 24
	}

	if m.err != nil {
		errBox := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("9")).
			Padding(1, 3).
			Width(minInt(width-4, 76)).
			Render(fmt.Sprintf("❌ Error: %v\n\n%s",
				m.err,
				footerHintStyle.Render("[Enter / Backspace / Esc] Go Back  •  [q / Ctrl+C] Quit"),
			))
		return lipgloss.Place(width, termHeight, lipgloss.Center, lipgloss.Center, errBox)
	}

	switch m.state {
	case StateSystemHealthCheck:
		return renderSystemHealthCheck(m)

	case StateInstallingDependencies:
		return renderInstallingDependencies(m)

	case StateCheckingAPIKey:
		spinnerView := m.loadingSpinner.View()
		msg := lipgloss.NewStyle().Align(lipgloss.Center).Foreground(lipgloss.Color("99")).Render(m.loadingPhrase)
		finalUI := lipgloss.JoinVertical(lipgloss.Center, spinnerView, msg)
		return lipgloss.Place(width, termHeight, lipgloss.Center, lipgloss.Center, finalUI)

	case StateSetupAPIKey:
		title := lipgloss.NewStyle().Align(lipgloss.Center).Foreground(lipgloss.Color("99")).Bold(true).Render("Prowlarr API Key Not Found")
		subtitle := lipgloss.NewStyle().Align(lipgloss.Center).Render("Please enter your Prowlarr API Key to continue:")
		inputView := lipgloss.NewStyle().Align(lipgloss.Center).Render(m.setupInput.View())

		finalUI := lipgloss.JoinVertical(lipgloss.Center, title, "\n", subtitle, "\n", inputView, "\n", "[Enter] to continue • [Esc] to quit")
		return lipgloss.Place(width, termHeight, lipgloss.Center, lipgloss.Center, finalUI)

	case StateLoadingTorrent:
		spinnerView := m.loadingSpinner.View()
		loadingText := lipgloss.NewStyle().Foreground(lipgloss.Color("99")).Render(m.loadingPhrase)
		hint := footerHintStyle.Render("[Esc / Backspace] Cancel playback")

		finalUI := lipgloss.JoinVertical(lipgloss.Center, spinnerView, loadingText, "\n", hint)
		return lipgloss.Place(width, termHeight, lipgloss.Center, lipgloss.Center, finalUI)

	case StateFrontPage:
		if width < 30 || termHeight < 15 {
			return lipgloss.Place(width, termHeight, lipgloss.Center, lipgloss.Center, errorStyle.Render("Terminal too small. Please enlarge."))
		}

		subtitleStyle := lipgloss.NewStyle().Align(lipgloss.Center)
		enterInst := subtitleStyle.Render("[ ENTER ] to continue")
		historyInst := subtitleStyle.Render("[ H ] Watch History")
		setupInst := subtitleStyle.Render("[ S ] Setup & System Health")
		escInst := subtitleStyle.Render("[ ESC / Q ] to exit")

		items := []string{
			m.cachedFrontTitle,
			"\n\n",
		}

		if resumeState := getResumeStateForView(m); resumeState != nil {
			resumeTitle := resumeState.Title
			if resumeState.Season > 0 && resumeState.Episode > 0 {
				resumeTitle = fmt.Sprintf("%s S%02dE%02d", resumeState.Title, resumeState.Season, resumeState.Episode)
			} else if resumeState.EpisodeTitle != "" {
				resumeTitle = fmt.Sprintf("%s (%s)", resumeState.Title, resumeState.EpisodeTitle)
			}
			timeStr := ""
			if resumeState.TimePos > 0 {
				curM := int(resumeState.TimePos) / 60
				curS := int(resumeState.TimePos) % 60
				if resumeState.Duration > 0 {
					durM := int(resumeState.Duration) / 60
					durS := int(resumeState.Duration) % 60
					timeStr = fmt.Sprintf(" [%02d:%02d / %02d:%02d]", curM, curS, durM, durS)
				} else {
					timeStr = fmt.Sprintf(" [%02d:%02d]", curM, curS)
				}
			}
			resumeBox := lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("120")).
				Padding(0, 2).
				Align(lipgloss.Center).
				Render(fmt.Sprintf("▶ CONTINUE WATCHING: %s%s\n%s  •  %s",
					lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Bold(true).Render(resumeTitle),
					lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(timeStr),
					lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true).Render("Press [ C ] to Resume"),
					footerHintStyle.Render("[ D ] Dismiss")))
			items = append(items, resumeBox, "\n\n")
		}

		items = append(items,
			enterInst,
			"\n",
			historyInst,
			"\n",
			setupInst,
			"\n",
			escInst,
		)
		if !m.health.AllReady() {
			items = append(items, "\n\n", lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Align(lipgloss.Center).Render("⚠️  Some components need setup. Press [ S ] for 1-Click Auto-Installer."))
		}
		if m.updateInfo != nil && m.updateInfo.Available {
			updatePill := lipgloss.NewStyle().
				Foreground(lipgloss.Color("117")).
				Align(lipgloss.Center).
				Render(fmt.Sprintf("✨ Update available: %s (current: %s)  •  run 'goovie --update'", m.updateInfo.LatestVersion, m.updateInfo.CurrentVersion))
			items = append(items, "\n", updatePill)
		}

		finalUI := lipgloss.JoinVertical(lipgloss.Center, items...)
		cardLines := strings.Count(finalUI, "\n") + 1
		vAlign := lipgloss.Center
		if cardLines >= termHeight-1 {
			vAlign = lipgloss.Top
		}
		return lipgloss.Place(width, termHeight, lipgloss.Center, vAlign, finalUI)

	case StateModeSelect:
		if width < 30 || termHeight < 15 {
			return lipgloss.Place(width, termHeight, lipgloss.Center, lipgloss.Center, errorStyle.Render("Terminal too small. Please enlarge."))
		}

		labels := []struct {
			label   string
			r, g, b int
		}{
			{"MOVIE", 188, 38, 37},
			{"TV SHOW", 47, 81, 61},
			{"ANIME", 226, 147, 140},
		}

		movieCard := lipgloss.JoinVertical(lipgloss.Center,
			m.cacheMovies[m.activeWCell][m.cursor == 0],
			getStyledLabel(labels[0].label, m.activeWCell, m.cursor == 0, labels[0].r, labels[0].g, labels[0].b),
		)
		tvCard := lipgloss.JoinVertical(lipgloss.Center,
			m.cacheTV[m.activeWCell][m.cursor == 1],
			getStyledLabel(labels[1].label, m.activeWCell, m.cursor == 1, labels[1].r, labels[1].g, labels[1].b),
		)
		animeCard := lipgloss.JoinVertical(lipgloss.Center,
			m.cacheAnime[m.activeWCell][m.cursor == 2],
			getStyledLabel(labels[2].label, m.activeWCell, m.cursor == 2, labels[2].r, labels[2].g, labels[2].b),
		)

		var cardsBlock string
		if width < 100 {
			cardsBlock = lipgloss.JoinVertical(lipgloss.Center, movieCard, tvCard, animeCard)
		} else {
			spacingPad := strings.Repeat(" ", 6)
			cardsBlock = lipgloss.JoinHorizontal(lipgloss.Top, movieCard, spacingPad, tvCard, spacingPad, animeCard)
		}

		footerText := "[←/→] Select • [Enter] Choose • [h] History • [s] Setup • [Esc] Back • [q] Quit"
		if getResumeStateForView(m) != nil {
			footerText = "[c] Resume • " + footerText
		}
		footer := footerHintStyle.Copy().Align(lipgloss.Center).Render(footerText)

		titleBlock := m.cachedTitle
		if termHeight < 22 {
			titleBlock = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99")).Render("⚡ SELECT GENRE")
		}

		gap := ""
		if termHeight >= 30 {
			gap = "\n"
		}

		finalUI := lipgloss.JoinVertical(lipgloss.Center,
			titleBlock,
			gap,
			cardsBlock,
			gap,
			footer,
		)

		cardLines := strings.Count(finalUI, "\n") + 1
		vAlign := lipgloss.Center
		if cardLines >= termHeight-1 {
			vAlign = lipgloss.Top
		}
		return lipgloss.Place(width, termHeight, lipgloss.Center, vAlign, finalUI)

	case StateOriginSelect:
		boxBlock := renderBoxHeader("SELECT CONTENT TYPE", fmt.Sprintf("   %d/2", m.cursor+1))
		opts := []string{"Western", "Asian"}
		var optsUI string
		for i, opt := range opts {
			if i == m.cursor {
				optsUI += "      " + selectedRowStyle.Render(" • "+opt+" ") + "\n"
			} else {
				optsUI += fmt.Sprintf("         %s \n", opt)
			}
		}
		optsUI += "\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [Enter] Continue • [Backspace/Esc] Back") + "\n"
		return boxBlock + optsUI

	case StateAnimeTypeSelect:
		boxBlock := renderBoxHeader("SELECT MEDIA TYPE", fmt.Sprintf("   %d/%d", m.cursor+1, len(config.AnimeTypeOptions)))
		var optsUI string
		for i, opt := range config.AnimeTypeOptions {
			if i == m.cursor {
				optsUI += "      " + selectedRowStyle.Render(" • "+opt+" ") + "\n"
			} else {
				optsUI += fmt.Sprintf("         %s \n", opt)
			}
		}
		optsUI += "\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [Enter] Continue • [Backspace/Esc] Back") + "\n"
		return boxBlock + optsUI

	case StateSearch:
		modeStr := "MOVIE"
		if m.isAnime {
			modeStr = "ANIME " + strings.ToUpper(m.animeTypeFilter)
		} else if m.isTVShow {
			modeStr = "TV SHOW"
		}
		boxBlock := renderBoxHeader(fmt.Sprintf("ENTER %s TITLE", modeStr), "")
		inputStr := fmt.Sprintf("      %s", m.textInput.View())
		hint := "[Enter] Search • [Esc] Back"
		if !m.isAsian {
			hint = "[Enter] Search • [Tab] Trending • [Esc] Back"
		}
		footer := footerHintStyle.Render("    " + hint)
		return fmt.Sprintf("%s%s\n\n%s\n", boxBlock, inputStr, footer)

	case StateHistory:
		entries := m.historyEntries
		if !m.historyLoaded {
			entries, _ = config.LoadHistory()
		}
		cur := 0
		if len(entries) > 0 {
			cur = m.cursor + 1
		}
		boxBlock := renderBoxHeader("CONTINUE WATCHING HISTORY", fmt.Sprintf("   %d/%d", cur, len(entries)))
		if len(entries) == 0 {
			return boxBlock + "      No watch history yet.\n\n" + footerHintStyle.Render("    [Backspace/Esc] Back")
		}
		maxRows := termHeight - 10
		if maxRows < 5 {
			maxRows = 5
		}
		start, end := visibleWindow(m.cursor, len(entries), maxRows)
		var out strings.Builder
		out.WriteString(boxBlock)
		for i := start; i < end; i++ {
			e := entries[i]
			label := e.Title
			if e.Season > 0 && e.Episode > 0 {
				label = fmt.Sprintf("%s S%02dE%02d", e.Title, e.Season, e.Episode)
			} else if e.EpisodeTitle != "" {
				label = fmt.Sprintf("%s (%s)", e.Title, e.EpisodeTitle)
			}
			prog := ""
			if e.TimePos > 0 {
				cm, cs := int(e.TimePos)/60, int(e.TimePos)%60
				if e.Duration > 0 {
					dm, ds := int(e.Duration)/60, int(e.Duration)%60
					prog = fmt.Sprintf(" [%02d:%02d / %02d:%02d]", cm, cs, dm, ds)
				} else {
					prog = fmt.Sprintf(" [%02d:%02d]", cm, cs)
				}
			}
			rowText := padRightVisual(fmt.Sprintf("%2d. [%s] %s%s", i+1, strings.ToUpper(e.MediaType), label, prog), minInt(width-12, 76))
			if i == m.cursor {
				out.WriteString("    " + selectedRowStyle.Render("  ● "+rowText+"  ") + "\n")
			} else {
				out.WriteString("        " + rowText + "\n")
			}
		}
		out.WriteString("\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [Enter] Resume • [d] Remove • [Backspace/Esc] Back") + "\n")
		return out.String()

	case StateMovieSelect:
		movies := filteredMovies(m)
		var items [][2]string
		for _, r := range movies {
			year := r.Year
			if year == "" {
				year = r.ReleaseInfo
			}
			if len(year) > 4 {
				year = year[:4]
			}
			items = append(items, [2]string{r.Name, year})
		}
		if len(items) == 0 {
			if m.filterText != "" || m.filterActive {
				return renderFilterBar(m) + "\n  No movies match filter.\n\n  " + footerHintStyle.Render("[/] Edit Filter • [Esc] Clear Filter")
			}
			return "\n  ❌ No database matches found on Cinemeta.\n\n  " + footerHintStyle.Render("[Backspace/Esc] Back")
		}
		return renderFilterBar(m) + renderDatabaseMatchCamera("SELECT DATABASE MATCH", items, m.cursor, m.dbMatchSearch)

	case StateAnimeSelect:
		animes := filteredAnime(m)
		var items [][2]string
		for _, a := range animes {
			yearStr := "N/A"
			if a.Year > 0 {
				yearStr = fmt.Sprintf("%d", a.Year)
			}
			details := fmt.Sprintf("%s  •  %d Eps", yearStr, a.Episodes)
			items = append(items, [2]string{fmt.Sprintf("[%s] %s", a.Type, a.Title), details})
		}
		if len(items) == 0 {
			if m.filterText != "" || m.filterActive {
				return renderFilterBar(m) + "\n  No anime matches filter.\n\n  " + footerHintStyle.Render("[/] Edit Filter • [Esc] Clear Filter")
			}
			return "\n  ❌ No database matches found on AniList/Kitsu.\n\n  " + footerHintStyle.Render("[Backspace/Esc] Back")
		}
		return renderFilterBar(m) + renderDatabaseMatchCamera("SELECT DATABASE MATCH", items, m.cursor, m.dbMatchSearch)

	case StateAnikotoShowSelect:
		shows := filteredAnikotoShows(m)
		rawName := "SELECT PROVIDER RESULT :"
		if len(m.dbMatchSearch) > 0 {
			rawName += " " + m.dbMatchSearch
		}
		cur := 0
		if len(shows) > 0 {
			cur = m.cursor + 1
		}
		boxBlock := renderBoxHeader(rawName, fmt.Sprintf("   %d/%d", cur, len(shows))) + renderFilterBar(m)

		maxGlobalRows := termHeight - 10
		if maxGlobalRows < 5 {
			maxGlobalRows = 5
		}
		start, end := visibleWindow(m.cursor, len(shows), maxGlobalRows)

		var optsUI string
		for i := start; i < end; i++ {
			s := shows[i]
			title := truncateRunes(fmt.Sprintf("%d. %s", i+1, s.Title), width-12)
			if i == m.cursor {
				optsUI += "      " + selectedRowStyle.Render(" • "+title+" ") + "\n"
			} else {
				optsUI += fmt.Sprintf("         %s \n", title)
			}
		}
		optsUI += "\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [/] Filter • [0-9] Jump • [Enter] Choose • [Backspace/Esc] Back") + "\n"
		return boxBlock + optsUI

	case StateAnikotoEpSelect:
		eps := filteredAnikotoEps(m)
		rawName := "SELECT EPISODE NUMBER :"
		if len(m.dbMatchSearch) > 0 {
			rawName += " " + m.dbMatchSearch
		}
		cur := 0
		if len(eps) > 0 {
			cur = m.cursor + 1
		}
		boxBlock := renderBoxHeader(rawName, fmt.Sprintf("   %d/%d", cur, len(eps))) + renderFilterBar(m)

		maxGlobalRows := termHeight - 10
		if maxGlobalRows < 5 {
			maxGlobalRows = 5
		}
		start, end := visibleWindow(m.cursor, len(eps), maxGlobalRows)

		var optsUI string
		for i := start; i < end; i++ {
			ep := eps[i]
			title := fmt.Sprintf("%d. Episode %s", i+1, ep.Num)
			epKey := fmt.Sprintf("anime:%s:ep%s", m.anikotoWatchURL, ep.Num)
			watchedTag := ""
			if config.IsEpisodeWatched(epKey) {
				watchedTag = " [✓]"
			}
			if i == m.cursor {
				optsUI += "      " + selectedRowStyle.Render(" • "+title+watchedTag+" ") + "\n"
			} else {
				if watchedTag != "" {
					optsUI += fmt.Sprintf("         %s \033[32m[✓]\033[0m\n", title)
				} else {
					optsUI += fmt.Sprintf("         %s \n", title)
				}
			}
		}
		optsUI += "\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [/] Filter • [0-9] Jump • [Enter] Choose • [Backspace/Esc] Back") + "\n"
		return boxBlock + optsUI

	case StateAnikotoModeSelect:
		boxBlock := renderBoxHeader("SELECT AUDIO TRACK", "")
		opts := []string{"Japanese (with subtitles)", "English (dubbed)"}
		var optsUI string
		for i, opt := range opts {
			if i == m.cursor {
				optsUI += "      " + selectedRowStyle.Render(" • "+opt+" ") + "\n"
			} else {
				optsUI += fmt.Sprintf("         %s \n", opt)
			}
		}
		optsUI += "\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [Enter] Play • [Backspace/Esc] Back") + "\n"
		return boxBlock + optsUI

	case StateAsianShowSelect:
		shows := filteredAsianShows(m)
		rawName := "SELECT DRAMA RESULT :"
		if len(m.dbMatchSearch) > 0 {
			rawName += " " + m.dbMatchSearch
		}
		cur := 0
		if len(shows) > 0 {
			cur = m.cursor + 1
		}
		boxBlock := renderBoxHeader(rawName, fmt.Sprintf("   %d/%d", cur, len(shows))) + renderFilterBar(m)

		maxGlobalRows := termHeight - 10
		if maxGlobalRows < 5 {
			maxGlobalRows = 5
		}
		start, end := visibleWindow(m.cursor, len(shows), maxGlobalRows)

		var optsUI string
		for i := start; i < end; i++ {
			s := shows[i]
			title := truncateRunes(fmt.Sprintf("%d. %s (%s)", i+1, s.Title, strings.ToUpper(s.Type)), width-12)
			if i == m.cursor {
				optsUI += "      " + selectedRowStyle.Render(" • "+title+" ") + "\n"
			} else {
				optsUI += fmt.Sprintf("         %s \n", title)
			}
		}
		optsUI += "\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [/] Filter • [0-9] Jump • [Enter] Choose • [Backspace/Esc] Back") + "\n"
		return boxBlock + optsUI

	case StateAsianEpSelect:
		eps := filteredAsianEps(m)
		rawName := "SELECT EPISODE NUMBER :"
		if len(m.dbMatchSearch) > 0 {
			rawName += " " + m.dbMatchSearch
		}
		cur := 0
		if len(eps) > 0 {
			cur = m.cursor + 1
		}
		boxBlock := renderBoxHeader(rawName, fmt.Sprintf("   %d/%d", cur, len(eps))) + renderFilterBar(m)

		maxGlobalRows := termHeight - 10
		if maxGlobalRows < 5 {
			maxGlobalRows = 5
		}
		start, end := visibleWindow(m.cursor, len(eps), maxGlobalRows)

		var optsUI string
		for i := start; i < end; i++ {
			ep := eps[i]
			title := fmt.Sprintf("%d. Episode %s", i+1, ep.Title)
			epKey := fmt.Sprintf("asian:%s:%s", m.selectedAsianShow.Title, ep.Title)
			watchedTag := ""
			if config.IsEpisodeWatched(epKey) {
				watchedTag = " [✓]"
			}
			if i == m.cursor {
				optsUI += "      " + selectedRowStyle.Render(" • "+title+watchedTag+" ") + "\n"
			} else {
				if watchedTag != "" {
					optsUI += fmt.Sprintf("         %s \033[32m[✓]\033[0m\n", title)
				} else {
					optsUI += fmt.Sprintf("         %s \n", title)
				}
			}
		}
		optsUI += "\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [/] Filter • [0-9] Jump • [Enter] Play • [Backspace/Esc] Back") + "\n"
		return boxBlock + optsUI

	case StateTVShowSelect:
		shows := filteredTVShows(m)
		var items [][2]string
		for _, show := range shows {
			year := show.Premiered
			if len(year) >= 4 {
				year = year[:4]
			}
			items = append(items, [2]string{show.Name, year})
		}
		if len(items) == 0 {
			if m.filterText != "" || m.filterActive {
				return renderFilterBar(m) + "\n  No shows match filter.\n\n  " + footerHintStyle.Render("[/] Edit Filter • [Esc] Clear Filter")
			}
			return "\n  ❌ No database matches found.\n\n  " + footerHintStyle.Render("[Backspace/Esc] Back")
		}
		return renderFilterBar(m) + renderDatabaseMatchCamera("SELECT DATABASE MATCH", items, m.cursor, m.dbMatchSearch)

	case StateTVSeasonSelect:
		var opts []string
		for _, season := range m.tvSeasons {
			opts = append(opts, fmt.Sprintf("Season %d", season.Number))
		}
		return renderMenuCamera(opts, m.cursor, termHeight, fmt.Sprintf("📺 %s - Choose Target Season Pack:", m.selectedShow))

	case StateQuality:
		modeStr := "MOVIE"
		if m.isTVShow {
			modeStr = "TV SHOW"
		}
		boxBlock := renderBoxHeader(fmt.Sprintf("SELECT %s QUALITY", modeStr), "")
		var s strings.Builder
		s.WriteString(boxBlock)
		for i, opt := range config.QualityOptions {
			displayRow := fmt.Sprintf(" %s ", opt)
			if i == m.cursor {
				s.WriteString("  " + selectedRowStyle.Render("  ● "+displayRow+"  ") + "\n")
			} else {
				s.WriteString(fmt.Sprintf("      %s\n", displayRow))
			}
		}
		s.WriteString("\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [Enter] Search Torrents • [Backspace/Esc] Back") + "\n")
		return s.String()

	case StateTVFileSelect:
		files := filteredTVFiles(m)
		rawTitle := strings.ToUpper(m.currentQuery)
		spaced := strings.Join(strings.Split(rawTitle, ""), " ")
		bigTitle := strings.ReplaceAll(spaced, "   ", "     ")
		bigTitle = truncateRunes(bigTitle, width-6)

		dotted := centerStr(strings.Repeat("-", minInt(len(bigTitle)+8, width-4)), width)
		paddedTitle := centerStr(bigTitle, width)
		coloredTitle := strings.Replace(paddedTitle, bigTitle, fmt.Sprintf("\033[1;37m%s\033[0m", bigTitle), 1)

		rawQual := m.qualityFilter
		if rawQual == "All" || rawQual == "" {
			rawQual = "ANY QUALITY"
		} else {
			rawQual = strings.ToUpper(rawQual)
		}
		paddedQual := centerStr(rawQual, width)

		var s strings.Builder
		s.WriteString(fmt.Sprintf("\n%s\n%s\n%s\n%s\n\n", dotted, coloredTitle, dotted, paddedQual))

		rawName := "EPISODE NO: " + m.tvFileSearch
		spacedName := strings.Join(strings.Split(rawName, ""), " ")
		visibleLen := lipgloss.Width(spacedName) + 2
		padAmtHeader := 30 - visibleLen
		if padAmtHeader < 0 {
			padAmtHeader = 0
		}
		paddedName := spacedName + " _" + strings.Repeat(" ", padAmtHeader)

		topBorder := "    ┌" + strings.Repeat("─", 32) + "┐"
		headerText := fmt.Sprintf("    │ %s │", paddedName)
		bottomBorder := "    └" + strings.Repeat("─", 32) + "┘"

		currentLocal := 0
		if len(files) > 0 {
			currentLocal = m.cursor + 1
		}
		counterStr := ""
		if len(files) > 0 {
			counterStr = fmt.Sprintf("  |  %d/%d", currentLocal, len(files))
		}
		s.WriteString("\n" + topBorder + "\n" + headerText + counterStr + "\n" + bottomBorder + "\n")
		s.WriteString(renderFilterBar(m) + "\n")

		const maxLocalItems = 10
		start, end := visibleWindow(m.cursor, len(files), maxLocalItems)
		maxEpWidth := minInt(56, width-14)
		if maxEpWidth < 20 {
			maxEpWidth = 20
		}

		for i := start; i < end; i++ {
			isTarget := (i == m.cursor)
			fileText := files[i]

			fields := strings.Fields(fileText)
			if len(fields) > 1 && len(fields[0]) > 0 && fields[0][0] >= '0' && fields[0][0] <= '9' {
				fileText = strings.TrimSpace(strings.TrimPrefix(fileText, fields[0]))
			}

			epKey := fmt.Sprintf("tv:%s:s%02d:%s", m.selectedShow, m.selectedSeason, files[i])
			watched := config.IsEpisodeWatched(epKey)
			paddedEp := padRightVisual(fileText, maxEpWidth)

			if isTarget {
				watchedTag := ""
				if watched {
					watchedTag = " [✓]"
				}
				s.WriteString("  " + selectedRowStyle.Render("  ● "+paddedEp+watchedTag+"  ") + "\n")
			} else {
				watchedTag := ""
				if watched {
					watchedTag = " \033[32m[✓]\033[0m"
				}
				s.WriteString(fmt.Sprintf("      %s%s\n", paddedEp, watchedTag))
			}
		}

		s.WriteString("\n" + footerHintStyle.Render("    [↑/↓ or j/k] Select • [/] Filter • [0-9] Jump Ep • [Enter] Stream • [Backspace/Esc] Back") + "\n")
		return s.String()

	case StateLoading:
		spinnerView := m.loadingSpinner.View()
		purpleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("99"))
		hint := footerHintStyle.Render("[Esc / Backspace] Cancel")
		content := lipgloss.JoinVertical(lipgloss.Center, spinnerView, purpleStyle.Render(m.loadingPhrase), "\n", hint)
		return lipgloss.Place(width, termHeight, lipgloss.Center, lipgloss.Center, content)

	case StateList:
		rawTitle := strings.ToUpper(m.currentQuery)
		spaced := strings.Join(strings.Split(rawTitle, ""), " ")
		bigTitle := strings.ReplaceAll(spaced, "   ", "     ")
		bigTitle = truncateRunes(bigTitle, width-6)

		dotted := centerStr(strings.Repeat("-", minInt(len(bigTitle)+8, width-4)), width)
		paddedTitle := centerStr(bigTitle, width)
		coloredTitle := strings.Replace(paddedTitle, bigTitle, fmt.Sprintf("\033[1;37m%s\033[0m", bigTitle), 1)

		rawQual := m.qualityFilter
		if rawQual == "All" || rawQual == "" {
			rawQual = "ANY QUALITY"
		} else {
			rawQual = strings.ToUpper(rawQual)
		}
		paddedQual := centerStr(fmt.Sprintf("%s  •  Sort: %s", rawQual, sortModeLabel(m.sortMode)), width)

		var s strings.Builder
		s.WriteString(fmt.Sprintf("\n%s\n%s\n%s\n%s\n", dotted, coloredTitle, dotted, paddedQual))
		s.WriteString(renderFilterBar(m) + "\n")

		groups, filteredTotal := filteredGroups(m)
		var rows []renderRow
		var highlightedResult *prowlarr.ProwlarrResult
		globalMovieCounter := 0

		// Compute responsive release title column width so rows never wrap even on narrow Hyprland panes
		fixedColsWidth := 48
		if m.isTVShow {
			fixedColsWidth = 60
		}
		titleColWidth := width - fixedColsWidth
		if titleColWidth > 42 {
			titleColWidth = 42
		}
		if titleColWidth < 18 {
			titleColWidth = 18
		}

		for _, g := range groups {
			if g.Status == "No Matches" || (g.Status == "Complete" && len(g.Results) == 0) {
				continue
			}

			rawName := strings.ToUpper(g.Name)
			spacedName := strings.Join(strings.Split(rawName, ""), " ")
			spacedName = padRightVisual(spacedName, 30)

			topBorder := "    ┌" + strings.Repeat("─", 32) + "┐"
			headerText := fmt.Sprintf("    │ %s │", spacedName)
			bottomBorder := "    └" + strings.Repeat("─", 32) + "┘"

			const maxLocalItems = 6
			localCursor := -1
			if m.cursor >= globalMovieCounter && m.cursor < globalMovieCounter+len(g.Results) {
				localCursor = m.cursor - globalMovieCounter
			}

			currentLocal := 0
			if localCursor != -1 {
				currentLocal = localCursor + 1
			}

			var counterStr string
			if g.Status == "Loading..." {
				counterStr = "  |  ⏳"
			} else if len(g.Results) > 0 {
				counterStr = fmt.Sprintf("  |  %d/%d", currentLocal, len(g.Results))
			}

			middleRow := headerText + counterStr

			rows = append(rows, renderRow{text: topBorder})
			rows = append(rows, renderRow{text: middleRow})
			rows = append(rows, renderRow{text: bottomBorder})

			if len(g.Results) == 0 {
				rows = append(rows, renderRow{text: "     ⏳ Scanning peer tables..."})
				rows = append(rows, renderRow{text: ""})
				continue
			}

			start, end := visibleWindow(maxInt(0, localCursor), len(g.Results), maxLocalItems)
			if localCursor == -1 {
				start, end = 0, minInt(maxLocalItems, len(g.Results))
			}

			for i := start; i < end; i++ {
				res := g.Results[i]
				isTarget := (globalMovieCounter+i == m.cursor)
				if isTarget {
					resCopy := res
					highlightedResult = &resCopy
				}
				sizeGB := float64(res.Size) / (1024 * 1024 * 1024)

				releaseTitle := res.Title
				if releaseTitle == "" {
					releaseTitle = m.currentQuery
				}
				titleCol := padRightVisual(releaseTitle, titleColWidth)
				seederCol := padRightVisual(fmt.Sprintf("%d Seed", res.Seeders), 9)
				sizeCol := padRightVisual(fmt.Sprintf("%.2f GB", sizeGB), 9)

				format := "Unknown"
				icon := "📀"
				t := strings.ToLower(res.Title)
				if strings.Contains(t, "x265") || strings.Contains(t, "hevc") || strings.Contains(t, "psa") {
					icon = "⚡"
				}
				if strings.Contains(t, "bluray") || strings.Contains(t, "blu-ray") || strings.Contains(t, "bdrip") || strings.Contains(t, "brrip") {
					format = "BluRay"
				} else if strings.Contains(t, "web-dl") || strings.Contains(t, "webdl") {
					format = "WEB-DL"
				} else if strings.Contains(t, "webrip") || strings.Contains(t, "web") {
					format = "WEBRip"
				} else if strings.Contains(t, "hdrip") {
					format = "HDRip"
				} else if strings.Contains(t, "hdtv") {
					format = "HDTV"
				} else if strings.Contains(t, "dvd") {
					format = "DVD"
				} else if strings.Contains(t, "cam") || strings.Contains(t, "ts") || strings.Contains(t, "telesync") {
					format = "CAM/TS"
				}
				formatCol := fmt.Sprintf("%s %-7s", icon, format)

				displayRow := fmt.Sprintf("%s │ %s │ %s │ %s", titleCol, seederCol, sizeCol, formatCol)
				if m.isTVShow {
					displayRow += " │ PACK"
				}

				if isTarget {
					rows = append(rows, renderRow{isTarget: true, text: "  " + selectedRowStyle.Render("  ● "+displayRow+"  ")})
				} else {
					rows = append(rows, renderRow{isTarget: false, text: "      " + displayRow})
				}
			}

			globalMovieCounter += len(g.Results)
			rows = append(rows, renderRow{text: ""})
		}

		if filteredTotal == 0 && m.pendingSearch == 0 {
			if m.filterText != "" {
				s.WriteString("     No torrents match filter.\n\n")
				s.WriteString("     " + footerHintStyle.Render("[/] Edit Filter • [Esc] Clear Filter • [q] Quit") + "\n")
				return s.String()
			}
			s.WriteString("     ❌ No unmasked swarms found.\n\n")
			s.WriteString("     " + footerHintStyle.Render("[Backspace/Esc] Change Quality / Search • [q] Quit") + "\n")
			return s.String()
		}

		maxGlobalRows := termHeight - 13
		if maxGlobalRows < 5 {
			maxGlobalRows = 5
		}

		targetRowIdx := 0
		for i, r := range rows {
			if r.isTarget {
				targetRowIdx = i
				break
			}
		}

		startGlobal, endGlobal := visibleWindow(targetRowIdx, len(rows), maxGlobalRows)
		for i := startGlobal; i < endGlobal; i++ {
			s.WriteString(rows[i].text + "\n")
		}

		if highlightedResult != nil {
			detail := fmt.Sprintf("Selected: %s  (%s • %d seeders • %.2f GB)",
				truncateRunes(highlightedResult.Title, maxInt(20, width-16)),
				highlightedResult.Indexer,
				highlightedResult.Seeders,
				float64(highlightedResult.Size)/(1024*1024*1024),
			)
			s.WriteString("\n    " + lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Render(detail))
		}
		s.WriteString("\n    " + footerHintStyle.Render("[↑/↓ or j/k] Select • [/] Filter • [t] Sort • [Enter] Stream • [Backspace/Esc] Back • [q] Quit") + "\n")

		return s.String()
	}
	return ""
}

func visibleWindow(cursor, total, maxRows int) (int, int) {
	if total <= 0 {
		return 0, 0
	}
	if maxRows <= 0 {
		maxRows = 1
	}
	start := cursor - (maxRows / 2)
	if start < 0 {
		start = 0
	}
	end := start + maxRows
	if end > total {
		end = total
		start = end - maxRows
		if start < 0 {
			start = 0
		}
	}
	return start, end
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
