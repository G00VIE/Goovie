package tui

import (
	"fmt"
	"math/rand"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bubble-stream/internal/bittorrent"
	"bubble-stream/internal/config"
	"bubble-stream/internal/player"
	"bubble-stream/internal/prowlarr"
	"bubble-stream/internal/sysutil"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func resolveAnikotoWithSkipCmd(malID int, epNum, epToken, mode, watchURL string) tea.Cmd {
	return func() tea.Msg {
		player.ResetSkipTimestamps()
		var wg sync.WaitGroup
		if malID > 0 && epNum != "" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				player.FetchAniSkip(malID, epNum)
			}()
		}

		msg := player.RaceAnikotoStreamsCmd(epToken, mode, watchURL)()

		done := make(chan struct{})
		go func() {
			wg.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
		}
		return msg
	}
}

func isFilterableState(state int) bool {
	switch state {
	case StateMovieSelect, StateTVShowSelect, StateAnimeSelect,
		StateAnikotoShowSelect, StateAnikotoEpSelect,
		StateAsianShowSelect, StateAsianEpSelect,
		StateTVFileSelect, StateList:
		return true
	}
	return false
}

func (m *Model) ensureFilterInput() {
	if !m.filterInit {
		m.filterInput = textinput.New()
		m.filterInput.Placeholder = "Type to filter..."
		m.filterInit = true
	}
}

func (m *Model) clearFilter() {
	m.ensureFilterInput()
	m.filterActive = false
	m.filterText = ""
	m.filterInput.SetValue("")
	m.filterInput.Blur()
}

func matchesFilter(text, filter string) bool {
	if filter == "" {
		return true
	}
	return strings.Contains(strings.ToLower(text), strings.ToLower(filter))
}

func filteredMovies(m Model) []prowlarr.CinemetaMovie {
	if m.filterText == "" {
		return m.cinemetaMovies
	}
	var out []prowlarr.CinemetaMovie
	for _, item := range m.cinemetaMovies {
		if matchesFilter(item.Name+" "+item.Year+" "+item.ReleaseInfo, m.filterText) {
			out = append(out, item)
		}
	}
	return out
}

func filteredTVShows(m Model) []prowlarr.TVMazeShow {
	if m.filterText == "" {
		return m.tvShows
	}
	var out []prowlarr.TVMazeShow
	for _, item := range m.tvShows {
		if matchesFilter(item.Name+" "+item.Premiered, m.filterText) {
			out = append(out, item)
		}
	}
	return out
}

func filteredAnime(m Model) []prowlarr.JikanAnime {
	if m.filterText == "" {
		return m.animeList
	}
	var out []prowlarr.JikanAnime
	for _, item := range m.animeList {
		if matchesFilter(item.Title+" "+item.Type, m.filterText) {
			out = append(out, item)
		}
	}
	return out
}

func filteredAnikotoShows(m Model) []player.ShowResult {
	if m.filterText == "" {
		return m.anikotoShows
	}
	var out []player.ShowResult
	for _, item := range m.anikotoShows {
		if matchesFilter(item.Title, m.filterText) {
			out = append(out, item)
		}
	}
	return out
}

func filteredAnikotoEps(m Model) []player.EpisodeResult {
	if m.filterText == "" {
		return m.anikotoEpisodes
	}
	var out []player.EpisodeResult
	for _, item := range m.anikotoEpisodes {
		if matchesFilter("Episode "+item.Num, m.filterText) {
			out = append(out, item)
		}
	}
	return out
}

func filteredAsianShows(m Model) []player.AsianShow {
	if m.filterText == "" {
		return m.asianShows
	}
	var out []player.AsianShow
	for _, item := range m.asianShows {
		if matchesFilter(item.Title+" "+item.Type, m.filterText) {
			out = append(out, item)
		}
	}
	return out
}

func filteredAsianEps(m Model) []player.AsianEpisode {
	if m.filterText == "" {
		return m.asianEpisodes
	}
	var out []player.AsianEpisode
	for _, item := range m.asianEpisodes {
		if matchesFilter("Episode "+item.Title, m.filterText) {
			out = append(out, item)
		}
	}
	return out
}

func filteredTVFiles(m Model) []string {
	if m.filterText == "" {
		return m.tvFiles
	}
	var out []string
	for _, f := range m.tvFiles {
		if matchesFilter(f, m.filterText) {
			out = append(out, f)
		}
	}
	return out
}

func isHEVCRelease(title string) bool {
	t := strings.ToLower(title)
	return strings.Contains(t, "x265") || strings.Contains(t, "hevc") || strings.Contains(t, "av1") || strings.Contains(t, "psa")
}

func sortModeLabel(mode int) string {
	switch mode {
	case SortBySizeAsc:
		return "Size ↑"
	case SortBySizeDesc:
		return "Size ↓"
	case SortByHEVC:
		return "HEVC First"
	default:
		return "Seeders ↓"
	}
}

func filteredGroups(m Model) ([]prowlarr.IndexerGroup, int) {
	out := make([]prowlarr.IndexerGroup, 0, len(m.groups))
	total := 0
	for _, g := range m.groups {
		gCopy := g
		var matched []prowlarr.ProwlarrResult
		for _, res := range g.Results {
			if matchesFilter(res.Title+" "+g.Name, m.filterText) {
				matched = append(matched, res)
			}
		}
		sort.SliceStable(matched, func(i, j int) bool {
			switch m.sortMode {
			case SortBySizeAsc:
				if matched[i].Size != matched[j].Size {
					return matched[i].Size < matched[j].Size
				}
			case SortBySizeDesc:
				if matched[i].Size != matched[j].Size {
					return matched[i].Size > matched[j].Size
				}
			case SortByHEVC:
				hi, hj := isHEVCRelease(matched[i].Title), isHEVCRelease(matched[j].Title)
				if hi != hj {
					return hi
				}
			}
			return matched[i].Seeders > matched[j].Seeders
		})
		gCopy.Results = matched
		if gCopy.Status == "Complete" {
			total += len(matched)
		}
		out = append(out, gCopy)
	}
	return out, total
}

func firstUnwatchedIndex(count int, isWatched func(int) bool) int {
	anyWatched := false
	firstUnwatched := -1
	for i := 0; i < count; i++ {
		if isWatched(i) {
			anyWatched = true
		} else if firstUnwatched == -1 {
			firstUnwatched = i
		}
	}
	if anyWatched && firstUnwatched >= 0 {
		return firstUnwatched
	}
	return 0
}

func (m Model) moveCursorUp() Model {
	if m.state != StateModeSelect && m.cursor > 0 {
		m.cursor--
	}
	return m
}

func (m Model) moveCursorDown() Model {
	switch m.state {
	case StateAnimeTypeSelect:
		if m.cursor < len(config.AnimeTypeOptions)-1 {
			m.cursor++
		}
	case StateMovieSelect:
		if m.cursor < len(filteredMovies(m))-1 {
			m.cursor++
		}
	case StateTVShowSelect:
		if m.cursor < len(filteredTVShows(m))-1 {
			m.cursor++
		}
	case StateTVSeasonSelect:
		if m.cursor < len(m.tvSeasons)-1 {
			m.cursor++
		}
	case StateQuality:
		if m.cursor < len(config.QualityOptions)-1 {
			m.cursor++
		}
	case StateList:
		_, total := filteredGroups(m)
		if m.cursor < total-1 {
			m.cursor++
		}
	case StateTVFileSelect:
		if m.cursor < len(filteredTVFiles(m))-1 {
			m.cursor++
		}
	case StateAnimeSelect:
		if m.cursor < len(filteredAnime(m))-1 {
			m.cursor++
		}
	case StateAnikotoShowSelect:
		if m.cursor < len(filteredAnikotoShows(m))-1 {
			m.cursor++
		}
	case StateAnikotoEpSelect:
		if m.cursor < len(filteredAnikotoEps(m))-1 {
			m.cursor++
		}
	case StateAnikotoModeSelect:
		if m.cursor < 1 {
			m.cursor++
		}
	case StateAsianShowSelect:
		if m.cursor < len(filteredAsianShows(m))-1 {
			m.cursor++
		}
	case StateOriginSelect:
		if m.cursor < 1 {
			m.cursor++
		}
	case StateAsianEpSelect:
		if m.cursor < len(filteredAsianEps(m))-1 {
			m.cursor++
		}
	case StateHistory:
		if m.cursor < len(m.historyEntries)-1 {
			m.cursor++
		}
	}
	return m
}

func (m Model) goBackOneScreen() (Model, tea.Cmd) {
	m.dbMatchSearch = ""
	m.tvFileSearch = ""
	m.statusMessage = ""
	m.clearFilter()

	switch m.state {
	case StateSystemHealthCheck:
		m.state = StateFrontPage
		return m, tea.ClearScreen
	case StateInstallingDependencies:
		if m.installComplete {
			m.state = StateSystemHealthCheck
			return m, tea.ClearScreen
		}
		return m, nil
	case StateModeSelect:
		m.state = StateFrontPage
		return m, tea.ClearScreen
	case StateOriginSelect:
		m.state = StateModeSelect
		if m.isTVShow {
			m.cursor = 1
		} else {
			m.cursor = 0
		}
		return m, tea.ClearScreen
	case StateAnimeTypeSelect:
		m.state = StateModeSelect
		m.cursor = 2
		return m, tea.ClearScreen
	case StateSearch:
		if m.isAnime {
			m.state = StateAnimeTypeSelect
		} else {
			m.state = StateOriginSelect
		}
		m.cursor = 0
		return m, tea.ClearScreen
	case StateMovieSelect, StateTVShowSelect, StateAnimeSelect:
		m.state = StateSearch
		m.cursor = 0
		return m, nil
	case StateQuality:
		if m.isTVShow {
			m.state = StateTVSeasonSelect
		} else {
			m.state = StateMovieSelect
		}
		m.cursor = 0
		return m, nil
	case StateList:
		m.state = StateQuality
		m.cursor = 0
		return m, nil
	case StateTVSeasonSelect:
		m.state = StateTVShowSelect
		m.cursor = 0
		return m, nil
	case StateTVFileSelect:
		m.state = StateList
		m.cursor = 0
		return m, nil
	case StateAnikotoShowSelect:
		m.state = StateAnimeSelect
		m.cursor = 0
		return m, nil
	case StateAnikotoEpSelect:
		m.state = StateAnikotoShowSelect
		m.cursor = 0
		return m, nil
	case StateAnikotoModeSelect:
		m.state = StateAnikotoEpSelect
		m.cursor = 0
		return m, nil
	case StateAsianShowSelect:
		m.state = StateSearch
		m.cursor = 0
		return m, nil
	case StateAsianEpSelect:
		m.state = StateAsianShowSelect
		m.cursor = 0
		return m, nil
	case StateHistory:
		if m.hasPrevState {
			m.state = m.prevState
		} else {
			m.state = StateFrontPage
		}
		m.cursor = 0
		return m, tea.ClearScreen
	case StateLoadingTorrent:
		player.KillActivePlayer()
		if m.hasPrevState {
			m.state = m.prevState
		} else {
			m.state = StateFrontPage
		}
		return m, tea.ClearScreen
	case StateLoading:
		if m.hasPrevState {
			m.state = m.prevState
		} else {
			m.state = StateSearch
		}
		return m, tea.ClearScreen
	}
	return m, nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if errMsg, ok := msg.(prowlarr.ErrMsg); ok {
		m.err = errMsg.Err
		if m.state == StateLoading || m.state == StateLoadingTorrent {
			if m.hasPrevState {
				m.state = m.prevState
			} else {
				m.state = StateModeSelect
			}
		} else {
			m.prevState = m.state
			m.hasPrevState = true
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.loadingSpinner, cmd = m.loadingSpinner.Update(msg)
		return m, cmd

	case LoadingTickMsg:
		m.loadingPhrase = LoadingPhrases[rand.Intn(len(LoadingPhrases))]
		return m, tickLoadingText()

	case player.PlayerFinishedMsg:
		sysutil.PurgeAllTempData()

		meaningfulWatch := false
		if state, err := config.LoadResumeState(); err == nil && state != nil {
			if state.Duration > 0 && state.TimePos >= (state.Duration*0.75) {
				meaningfulWatch = true
			} else if state.Duration <= 0 && state.TimePos >= 300 {
				meaningfulWatch = true
			}

			if state.Duration > 0 && state.TimePos >= (state.Duration-30) {
				_ = config.ClearResumeState()
			} else if state.TimePos > 0 {
				_ = config.SaveResumeState(*state)
			}
		}

		// Close idle engine before pruning so SQLite piece DB handles are cleanly released on Windows & Linux
		bittorrent.CloseGlobalEngine()
		_ = config.PruneTorrentCache(config.GetCacheLimitGB(), "")
		m.refreshCachedState()

		targetReturn := StateModeSelect
		if m.hasReturnState {
			targetReturn = m.returnStateAfterPlayback
		}

		if msg.Err != nil {
			m.err = msg.Err
			m.prevState = targetReturn
			m.hasPrevState = true
			m.state = targetReturn
			return m, tea.ClearScreen
		}

		switch targetReturn {
		case StateAsianEpSelect:
			eps := filteredAsianEps(m)
			if meaningfulWatch && m.cursor >= 0 && m.cursor < len(eps) {
				_ = config.MarkEpisodeWatched(fmt.Sprintf("asian:%s:%s", m.selectedAsianShow.Title, eps[m.cursor].Title))
				if m.cursor < len(eps)-1 {
					m.cursor++
				}
			}
			m.state = StateAsianEpSelect
		case StateAnikotoEpSelect:
			eps := filteredAnikotoEps(m)
			if meaningfulWatch && m.cursor >= 0 && m.cursor < len(eps) {
				_ = config.MarkEpisodeWatched(fmt.Sprintf("anime:%s:ep%s", m.anikotoWatchURL, eps[m.cursor].Num))
				if m.cursor < len(eps)-1 {
					m.cursor++
				}
			}
			m.state = StateAnikotoEpSelect
		case StateTVFileSelect:
			files := filteredTVFiles(m)
			if meaningfulWatch && m.cursor >= 0 && m.cursor < len(files) {
				_ = config.MarkEpisodeWatched(fmt.Sprintf("tv:%s:s%02d:%s", m.selectedShow, m.selectedSeason, files[m.cursor]))
				if m.cursor < len(files)-1 {
					m.cursor++
				}
			}
			m.state = StateTVFileSelect
		default:
			m.state = targetReturn
		}
		return m, tea.ClearScreen

	case UpdateAvailableMsg:
		m.updateInfo = msg.Info
		return m, nil

	case SystemHealthMsg:
		m.health = msg.Health
		m.refreshCachedState()
		if m.health.AllReady() {
			m.state = StateFrontPage
			return m, tea.ClearScreen
		}
		m.state = StateSystemHealthCheck
		return m, tea.ClearScreen

	case InstallProgressMsg:
		m.installProgress = msg.Step
		if m.installChan != nil {
			return m, waitForInstallProgress(m.installChan)
		}
		return m, nil

	case InstallFinishedMsg:
		m.installComplete = true
		m.installErr = msg.Err
		m.health = sysutil.CheckSystemHealth()
		m.refreshCachedState()
		return m, tea.ClearScreen

	case tea.WindowSizeMsg:
		m.terminalHeight = msg.Height
		m.terminalWidth = msg.Width

		spacing := 6
		wCell := (m.terminalWidth - (2 * spacing) - 4) / 3

		maxImgHeight := m.terminalHeight - 11
		if maxImgHeight < 6 {
			maxImgHeight = 6
		}
		maxWFromHeight := maxImgHeight * 2
		if wCell > maxWFromHeight {
			wCell = maxWFromHeight
		}

		if wCell > 65 {
			wCell = 65
		}
		if wCell < 18 {
			wCell = 18
		}

		bestDist := 9999
		bestW := 26
		for k := range m.cacheMovies {
			dist := k - wCell
			if dist < 0 {
				dist = -dist
			}
			if dist < bestDist {
				bestDist = dist
				bestW = k
			}
		}
		m.activeWCell = bestW

		return m, nil

	case tea.KeyMsg:
		key := msg.String()

		if key == "ctrl+c" {
			player.KillActivePlayer()
			return m, tea.Quit
		}

		// Dismissible error state: never trap user or reset their category/show context
		if m.err != nil {
			switch key {
			case "enter", "backspace", "esc", " ":
				m.err = nil
				if m.hasPrevState {
					m.state = m.prevState
				}
				return m, tea.ClearScreen
			case "q":
				return m, tea.Quit
			}
			return m, nil
		}

		// Interactive '/' list filter input handling
		if m.filterActive {
			switch key {
			case "esc":
				m.clearFilter()
				m.cursor = 0
				return m, nil
			case "enter":
				m.filterActive = false
				m.filterInput.Blur()
				return m, nil
			default:
				var fCmd tea.Cmd
				m.filterInput, fCmd = m.filterInput.Update(msg)
				m.filterText = strings.TrimSpace(m.filterInput.Value())
				m.cursor = 0
				return m, fCmd
			}
		}

		switch key {
		case "/":
			if isFilterableState(m.state) {
				m.ensureFilterInput()
				m.filterActive = true
				m.filterInput.SetValue(m.filterText)
				m.filterInput.Focus()
				return m, nil
			}

		case "t", "T":
			if m.state == StateList {
				m.sortMode = (m.sortMode + 1) % 4
				m.cursor = 0
				return m, nil
			}

		case "esc":
			if isFilterableState(m.state) && m.filterText != "" {
				m.clearFilter()
				m.cursor = 0
				return m, nil
			}
			if m.state == StateFrontPage || m.state == StateSetupAPIKey {
				return m, tea.Quit
			}
			return m.goBackOneScreen()

		case "q":
			if m.state == StateSystemHealthCheck || m.state == StateModeSelect || m.state == StateFrontPage || m.state == StateList {
				return m, tea.Quit
			}

		case "s", "S":
			if m.state == StateModeSelect || m.state == StateFrontPage {
				m.health = sysutil.CheckSystemHealth()
				m.refreshCachedState()
				m.statusMessage = ""
				m.state = StateSystemHealthCheck
				return m, tea.ClearScreen
			}

		case "d", "D":
			if m.state == StateFrontPage || m.state == StateModeSelect {
				_ = config.ClearResumeState()
				m.refreshCachedState()
				return m, nil
			}
			if m.state == StateHistory && m.cursor >= 0 && m.cursor < len(m.historyEntries) {
				_ = config.RemoveHistoryEntry(m.historyEntries[m.cursor].ID)
				m.refreshCachedState()
				if m.cursor >= len(m.historyEntries) && m.cursor > 0 {
					m.cursor = len(m.historyEntries) - 1
				}
				return m, nil
			}

		case "c", "C":
			if m.state == StateSystemHealthCheck {
				curMB := config.GetDownloadCacheMB()
				nextMB := 256
				switch curMB {
				case 150:
					nextMB = 256
				case 256:
					nextMB = 512
				case 512:
					nextMB = 1024
				case 1024:
					nextMB = 150
				default:
					nextMB = 256
				}
				if err := config.SaveDownloadCacheMB(nextMB); err != nil {
					m.statusMessage = fmt.Sprintf("⚠ Failed to save cache setting: %v", err)
				} else {
					m.statusMessage = ""
				}
				return m, nil
			}
			if m.state == StateFrontPage || m.state == StateModeSelect {
				var resumeState *config.ResumeState
				if m.resumeLoaded {
					resumeState = m.cachedResume
				} else if rs, err := config.LoadResumeState(); err == nil {
					resumeState = rs
				}
				if resumeState != nil && resumeState.Target != "" {
					player.ResetSkipTimestamps()
					target := resumeState.Target
					if resumeState.MediaType == "anime" && player.GlobalProxy != nil {
						target = player.GlobalProxy.Register(resumeState.Target, resumeState.Referer)
					}
					startPos := 0.0
					if config.AutoResume {
						startPos = resumeState.TimePos
					}
					m.prevState = m.state
					m.hasPrevState = true
					m.returnStateAfterPlayback = m.state
					m.hasReturnState = true
					m.state = StateLoadingTorrent
					m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
					return m, tea.Batch(tea.ClearScreen, m.loadingSpinner.Tick, player.LaunchPlayerWithResume(target, resumeState.FileIndex, resumeState.Referer, resumeState.SubtitleURL, startPos))
				}
			}

		case "x", "X":
			if m.state == StateSystemHealthCheck {
				bittorrent.CloseGlobalEngine()
				if err := config.ClearTorrentCache(); err != nil {
					m.statusMessage = fmt.Sprintf("⚠ Cache clear partial: %v", err)
				} else {
					m.statusMessage = "✓ Torrent cache cleared"
				}
				m.refreshCachedState()
				return m, nil
			}

		case "l", "L":
			if m.state == StateSystemHealthCheck {
				curGB := config.GetCacheLimitGB()
				nextGB := 10
				switch curGB {
				case 10:
					nextGB = 5
				case 5:
					nextGB = 2
				case 2:
					nextGB = 0
				case 0:
					nextGB = 10
				default:
					nextGB = 10
				}
				if err := config.SaveCacheLimitGB(nextGB); err != nil {
					m.statusMessage = fmt.Sprintf("⚠ Failed to save cache limit: %v", err)
				} else {
					m.statusMessage = ""
				}
				return m, nil
			}
			if m.state == StateModeSelect {
				if m.cursor == 2 {
					m.cursor = 0
				} else {
					m.cursor++
				}
			}

		case "v", "V":
			if m.state == StateSystemHealthCheck {
				if err := config.SaveUpdateCheck(!config.IsUpdateCheckEnabled()); err != nil {
					m.statusMessage = fmt.Sprintf("⚠ Failed to save update setting: %v", err)
				} else {
					m.statusMessage = ""
				}
				return m, nil
			}

		case "w", "W":
			if m.state == StateSystemHealthCheck {
				if err := config.SaveWaylandCompat(!config.IsWaylandCompatEnabled()); err != nil {
					m.statusMessage = fmt.Sprintf("⚠ Failed to save Wayland setting: %v", err)
				} else {
					m.statusMessage = ""
				}
				return m, nil
			}

		case "k", "K":
			if m.state == StateSystemHealthCheck {
				nextMode := "prompt"
				switch config.SkipIntroMode {
				case "prompt":
					nextMode = "auto"
				case "auto":
					nextMode = "off"
				case "off":
					nextMode = "prompt"
				default:
					nextMode = "prompt"
				}
				if err := config.SaveSkipIntroMode(nextMode); err != nil {
					m.statusMessage = fmt.Sprintf("⚠ Failed to save skip mode: %v", err)
				} else {
					m.statusMessage = ""
				}
				return m, nil
			}
			if m.state != StateSearch && m.state != StateSetupAPIKey && m.state != StateFrontPage {
				return m.moveCursorUp(), nil
			}

		case "j", "J":
			if m.state != StateSearch && m.state != StateSetupAPIKey && m.state != StateSystemHealthCheck && m.state != StateFrontPage {
				return m.moveCursorDown(), nil
			}

		case "h", "H":
			if m.state == StateFrontPage || m.state == StateModeSelect {
				m.refreshCachedState()
				m.prevState = m.state
				m.hasPrevState = true
				m.cursor = 0
				m.state = StateHistory
				return m, tea.ClearScreen
			}

		case "tab":
			if m.state == StateSearch && !m.isAsian {
				m.prevState = StateSearch
				m.hasPrevState = true
				m.cursor = 0
				m.state = StateLoading
				m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
				if m.isAnime {
					return m, tea.Batch(m.loadingSpinner.Tick, prowlarr.FetchTrendingAnime(m.animeTypeFilter))
				} else if m.isTVShow {
					return m, tea.Batch(m.loadingSpinner.Tick, prowlarr.FetchTrendingTVShows())
				}
				return m, tea.Batch(m.loadingSpinner.Tick, prowlarr.FetchTrendingMovies())
			}

		case "r", "R":
			if m.state == StateSystemHealthCheck {
				if err := config.SaveAutoResume(!config.AutoResume); err != nil {
					m.statusMessage = fmt.Sprintf("⚠ Failed to save auto-resume: %v", err)
				} else {
					m.statusMessage = ""
				}
				return m, nil
			}

		case "up":
			return m.moveCursorUp(), nil

		case "down":
			return m.moveCursorDown(), nil

		case "left":
			if m.state == StateModeSelect {
				if m.cursor == 0 {
					m.cursor = 2
				} else {
					m.cursor--
				}
			}

		case "right":
			if m.state == StateModeSelect {
				if m.cursor == 2 {
					m.cursor = 0
				} else {
					m.cursor++
				}
			}

		case "enter":
			switch m.state {
			case StateSystemHealthCheck:
				m.statusMessage = ""
				m.state = StateFrontPage
				return m, tea.ClearScreen

			case StateInstallingDependencies:
				if m.installComplete {
					m.state = StateFrontPage
					return m, tea.ClearScreen
				}
				return m, nil

			case StateSetupAPIKey:
				key := strings.TrimSpace(m.setupInput.Value())
				if key != "" {
					if err := config.SaveConfig(key); err != nil {
						m.err = err
						m.prevState = StateSetupAPIKey
						m.hasPrevState = true
						return m, nil
					}
					m.state = StateFrontPage
					return m, tea.ClearScreen
				}
				return m, nil

			case StateFrontPage:
				m.state = StateModeSelect
				return m, tea.ClearScreen

			case StateModeSelect:
				m.textInput.SetValue("")
				if m.cursor == 0 {
					m.isTVShow, m.isAnime, m.isAsian = false, false, false
					m.state = StateOriginSelect
				} else if m.cursor == 1 {
					m.isTVShow, m.isAnime, m.isAsian = true, false, false
					m.state = StateOriginSelect
				} else if m.cursor == 2 {
					m.isTVShow, m.isAnime, m.isAsian = false, true, false
					m.state = StateAnimeTypeSelect
				}
				m.cursor = 0
				return m, nil

			case StateOriginSelect:
				if m.cursor == 0 {
					if !m.health.HasProwlarr {
						m.err = fmt.Errorf("Western Media requires Prowlarr. Press [s] on the main menu to auto-install")
						m.prevState = StateOriginSelect
						m.hasPrevState = true
						return m, nil
					}
					m.isAsian = false
				} else {
					if !m.health.HasBrowser {
						m.err = fmt.Errorf("K-Drama requires Edge or Chrome installed. Press [s] on the main menu to auto-install")
						m.prevState = StateOriginSelect
						m.hasPrevState = true
						return m, nil
					}
					m.isAsian = true
				}
				m.cursor = 0
				m.state = StateSearch
				return m, nil

			case StateAnimeTypeSelect:
				m.animeTypeFilter = config.AnimeTypeOptions[m.cursor]
				m.state = StateSearch
				m.cursor = 0
				return m, nil

			case StateSearch:
				if strings.TrimSpace(m.textInput.Value()) != "" {
					rawInput := strings.TrimSpace(m.textInput.Value())
					m.prevState = StateSearch
					m.hasPrevState = true
					m.cursor = 0
					m.state = StateLoading
					m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
					if m.isAsian {
						return m, tea.Batch(m.loadingSpinner.Tick, player.FetchAsianShowsCmd(rawInput, m.isTVShow))
					} else if m.isAnime {
						return m, tea.Batch(m.loadingSpinner.Tick, prowlarr.FetchAnime(rawInput, m.animeTypeFilter))
					} else if m.isTVShow {
						return m, tea.Batch(m.loadingSpinner.Tick, prowlarr.FetchTVShows(rawInput))
					} else {
						return m, tea.Batch(m.loadingSpinner.Tick, prowlarr.FetchCinemetaMovies(rawInput))
					}
				}

			case StateAsianShowSelect:
				shows := filteredAsianShows(m)
				if len(shows) > 0 && m.cursor < len(shows) {
					m.selectedAsianShow = shows[m.cursor]
					m.clearFilter()
					m.prevState = StateAsianShowSelect
					m.hasPrevState = true
					m.cursor = 0
					m.state = StateLoading
					m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
					return m, tea.Batch(m.loadingSpinner.Tick, player.FetchAsianEpisodesCmd(m.selectedAsianShow))
				}

			case StateAsianEpSelect:
				eps := filteredAsianEps(m)
				if len(eps) > 0 && m.cursor < len(eps) {
					chosenEp := eps[m.cursor]
					m.prevState = StateAsianEpSelect
					m.hasPrevState = true
					m.returnStateAfterPlayback = StateAsianEpSelect
					m.hasReturnState = true
					m.state = StateLoading
					m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
					return m, tea.Batch(m.loadingSpinner.Tick, player.FetchAsianStreamCmd(chosenEp.Link))
				}

			case StateMovieSelect:
				movies := filteredMovies(m)
				if len(movies) > 0 && m.cursor < len(movies) {
					chosen := movies[m.cursor]
					m.selectedMovieTitle = chosen.Name
					m.selectedImdbID = chosen.ID
					m.clearFilter()
					year := chosen.Year
					if year == "" {
						year = chosen.ReleaseInfo
					}
					if len(year) > 4 {
						year = year[:4]
					}
					if year != "" {
						m.currentQuery = fmt.Sprintf("%s %s", chosen.Name, year)
					} else {
						m.currentQuery = chosen.Name
					}
					m.cursor = 0
					m.state = StateQuality
					return m, nil
				}

			case StateAnimeSelect:
				animes := filteredAnime(m)
				if len(animes) > 0 && m.cursor < len(animes) {
					chosen := animes[m.cursor]
					m.selectedAnime = chosen
					m.clearFilter()
					m.prevState = StateAnimeSelect
					m.hasPrevState = true
					m.cursor = 0
					m.state = StateLoading
					m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
					return m, tea.Batch(m.loadingSpinner.Tick, player.FetchAnikotoShowsCmd(chosen.Title))
				}

			case StateAnikotoShowSelect:
				shows := filteredAnikotoShows(m)
				if len(shows) > 0 && m.cursor < len(shows) {
					chosen := shows[m.cursor]
					m.clearFilter()
					m.prevState = StateAnikotoShowSelect
					m.hasPrevState = true
					m.cursor = 0
					m.state = StateLoading
					m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
					return m, tea.Batch(m.loadingSpinner.Tick, player.FetchAnikotoEpisodesCmd(chosen.Slug))
				}

			case StateAnikotoEpSelect:
				eps := filteredAnikotoEps(m)
				if len(eps) > 0 && m.cursor < len(eps) {
					m.anikotoSelectedEp = eps[m.cursor]
					m.cursor = 0
					m.state = StateAnikotoModeSelect
					return m, nil
				}

			case StateAnikotoModeSelect:
				if m.cursor == 0 {
					m.anikotoMode = "sub"
				} else {
					m.anikotoMode = "dub"
				}
				m.prevState = StateAnikotoEpSelect
				m.hasPrevState = true
				m.returnStateAfterPlayback = StateAnikotoEpSelect
				m.hasReturnState = true
				// Restore cursor to selected episode so PlayerFinishedMsg advances the right episode
				for idx, ep := range m.anikotoEpisodes {
					if ep.ID == m.anikotoSelectedEp.ID {
						m.cursor = idx
						break
					}
				}
				m.state = StateLoading
				m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
				return m, tea.Batch(
					m.loadingSpinner.Tick,
					resolveAnikotoWithSkipCmd(m.selectedAnime.MalID, m.anikotoSelectedEp.Num, m.anikotoSelectedEp.Token, m.anikotoMode, m.anikotoWatchURL),
				)

			case StateTVShowSelect:
				shows := filteredTVShows(m)
				if len(shows) > 0 && m.cursor < len(shows) {
					chosen := shows[m.cursor]
					m.selectedShow = chosen.Name
					m.selectedImdbID = chosen.ResolveIMDB()
					m.clearFilter()
					m.prevState = StateTVShowSelect
					m.hasPrevState = true
					m.cursor = 0
					m.state = StateLoading
					m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
					return m, tea.Batch(m.loadingSpinner.Tick, prowlarr.FetchTVSeasons(chosen.ID))
				}

			case StateTVSeasonSelect:
				if len(m.tvSeasons) > 0 {
					chosen := m.tvSeasons[m.cursor]
					m.selectedSeason = chosen.Number
					m.selectedSeasonID = chosen.ID
					m.currentQuery = fmt.Sprintf("%s S%02d", m.selectedShow, m.selectedSeason)
					m.cursor = 0
					m.state = StateQuality
					return m, nil
				}

			case StateQuality:
				m.qualityFilter = config.QualityOptions[m.cursor]
				m.state = StateList
				m.clearFilter()
				m.groups = []prowlarr.IndexerGroup{}
				m.totalMovies = 0
				m.cursor = 0
				m.finishCounter = 0
				return m, prowlarr.FetchIndexers

			case StateList:
				groups, total := filteredGroups(m)
				if total == 0 {
					return m, nil
				}
				var chosen prowlarr.ProwlarrResult
				movieCounter := 0
				found := false
				for _, g := range groups {
					if g.Status == "No Matches" || (g.Status == "Complete" && len(g.Results) == 0) {
						continue
					}
					for _, res := range g.Results {
						if movieCounter == m.cursor {
							chosen = res
							found = true
							break
						}
						movieCounter++
					}
					if found {
						break
					}
				}
				if !found {
					return m, nil
				}

				resolvedMagnet := prowlarr.ResolveProxyLink(chosen, m.isAnime)
				if resolvedMagnet == "" {
					m.err = fmt.Errorf("failed to unmask torrent link for %q", chosen.Title)
					m.prevState = StateList
					m.hasPrevState = true
					return m, nil
				}

				if m.isTVShow {
					m.selectedMagnet = resolvedMagnet
					m.clearFilter()
					m.prevState = StateList
					m.hasPrevState = true
					m.state = StateLoading
					m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
					m.tvEpisodes = nil
					m.tvFiles = nil
					m.tvRawFiles = nil
					return m, tea.Batch(m.loadingSpinner.Tick, prowlarr.FetchTVFiles(resolvedMagnet), prowlarr.FetchTVEpisodes(m.selectedSeasonID))
				}

				player.ResetSkipTimestamps()
				m.prevState = StateList
				m.hasPrevState = true
				m.returnStateAfterPlayback = StateList
				m.hasReturnState = true
				m.state = StateLoadingTorrent
				m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
				movieTitle := m.selectedMovieTitle
				if movieTitle == "" {
					movieTitle = m.currentQuery
				}
				_ = config.SaveResumeState(config.ResumeState{
					MediaType: "movie",
					Title:     movieTitle,
					ImdbID:    m.selectedImdbID,
					Target:    resolvedMagnet,
				})
				m.refreshCachedState()
				return m, tea.Batch(tea.ClearScreen, m.loadingSpinner.Tick, player.LaunchPlayer(resolvedMagnet, "", "", ""))

			case StateHistory:
				if m.cursor >= 0 && m.cursor < len(m.historyEntries) {
					entry := m.historyEntries[m.cursor]
					rs := entry.ToResumeState()
					_ = config.SaveResumeState(rs)
					player.ResetSkipTimestamps()
					target := rs.Target
					if rs.MediaType == "anime" && player.GlobalProxy != nil {
						target = player.GlobalProxy.Register(rs.Target, rs.Referer)
					}
					startPos := 0.0
					if config.AutoResume {
						startPos = rs.TimePos
					}
					m.prevState = StateHistory
					m.hasPrevState = true
					m.returnStateAfterPlayback = StateHistory
					m.hasReturnState = true
					m.state = StateLoadingTorrent
					m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
					m.refreshCachedState()
					return m, tea.Batch(tea.ClearScreen, m.loadingSpinner.Tick, player.LaunchPlayerWithResume(target, rs.FileIndex, rs.Referer, rs.SubtitleURL, startPos))
				}

			case StateTVFileSelect:
				files := filteredTVFiles(m)
				if len(files) > 0 && m.cursor < len(files) {
					chosenLine := files[m.cursor]
					fields := strings.Fields(chosenLine)
					if len(fields) > 0 {
						targetIndex := fields[0]
						epNum := extractEpisodeNum(chosenLine)
						if epNum == 999999 {
							epNum = 0
						}
						player.ResetSkipTimestamps()
						m.prevState = StateTVFileSelect
						m.hasPrevState = true
						m.returnStateAfterPlayback = StateTVFileSelect
						m.hasReturnState = true
						m.state = StateLoadingTorrent
						m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
						_ = config.SaveResumeState(config.ResumeState{
							MediaType:    "tv",
							Title:        m.selectedShow,
							Season:       m.selectedSeason,
							Episode:      epNum,
							EpisodeTitle: chosenLine,
							ImdbID:       m.selectedImdbID,
							Target:       m.selectedMagnet,
							FileIndex:    targetIndex,
						})
						m.refreshCachedState()
						return m, tea.Batch(tea.ClearScreen, m.loadingSpinner.Tick, player.LaunchPlayer(m.selectedMagnet, targetIndex, "", ""))
					}
				}
			}

		case "backspace":
			if m.state == StateSearch {
				if len(m.textInput.Value()) == 0 {
					return m.goBackOneScreen()
				}
			} else if m.state == StateSetupAPIKey {
				// Let textinput handle backspace
			} else if m.state == StateTVFileSelect && len(m.tvFileSearch) > 0 {
				m.tvFileSearch = m.tvFileSearch[:len(m.tvFileSearch)-1]
				m = m.updateTVFileCursor()
			} else if (m.state == StateMovieSelect || m.state == StateTVShowSelect || m.state == StateAnimeSelect || m.state == StateAnikotoShowSelect || m.state == StateAnikotoEpSelect || m.state == StateAsianShowSelect || m.state == StateAsianEpSelect) && len(m.dbMatchSearch) > 0 {
				m.dbMatchSearch = m.dbMatchSearch[:len(m.dbMatchSearch)-1]
				m = m.updateDBMatchCursor()
			} else {
				return m.goBackOneScreen()
			}

		case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
			if m.state == StateSystemHealthCheck {
				if key == "1" {
					m.state = StateInstallingDependencies
					m.installProgress = "Starting auto-installer..."
					m.installErr = nil
					m.installComplete = false
					m.installChan = make(chan string, 10)
					return m, tea.Batch(tea.ClearScreen, m.loadingSpinner.Tick, startAutoInstallCmd(m.installChan), waitForInstallProgress(m.installChan))
				} else if key == "2" {
					m.statusMessage = ""
					m.state = StateFrontPage
					return m, tea.ClearScreen
				}
			} else if m.state == StateInstallingDependencies && m.installComplete {
				if key == "1" && m.installErr != nil {
					m.state = StateInstallingDependencies
					m.installProgress = "Retrying auto-installer..."
					m.installErr = nil
					m.installComplete = false
					m.installChan = make(chan string, 10)
					return m, tea.Batch(tea.ClearScreen, m.loadingSpinner.Tick, startAutoInstallCmd(m.installChan), waitForInstallProgress(m.installChan))
				} else if key == "2" {
					m.state = StateFrontPage
					return m, tea.ClearScreen
				}
			} else if m.state == StateTVFileSelect {
				if len(m.tvFileSearch) < 4 {
					m.tvFileSearch += key
					m = m.updateTVFileCursor()
				}
			} else if m.state == StateMovieSelect || m.state == StateTVShowSelect || m.state == StateAnimeSelect || m.state == StateAnikotoShowSelect || m.state == StateAnikotoEpSelect || m.state == StateAsianShowSelect || m.state == StateAsianEpSelect {
				if len(m.dbMatchSearch) < 4 {
					m.dbMatchSearch += key
					m = m.updateDBMatchCursor()
				}
			}
		}

	case prowlarr.CinemetaMsg:
		m.cinemetaMovies = msg
		m.state = StateMovieSelect
		m.cursor = 0
		return m, nil

	case prowlarr.AnimeMsg:
		m.animeList = msg
		m.state = StateAnimeSelect
		m.cursor = 0
		return m, nil

	case player.AnikotoShowsMsg:
		m.anikotoShows = msg
		m.state = StateAnikotoShowSelect
		m.cursor = 0
		m.dbMatchSearch = ""
		return m, nil

	case player.AnikotoEpsMsg:
		m.anikotoEpisodes = msg.Eps
		m.anikotoWatchURL = msg.WatchURL
		m.state = StateAnikotoEpSelect
		m.dbMatchSearch = ""
		m.cursor = firstUnwatchedIndex(len(m.anikotoEpisodes), func(i int) bool {
			return config.IsEpisodeWatched(fmt.Sprintf("anime:%s:ep%s", m.anikotoWatchURL, m.anikotoEpisodes[i].Num))
		})
		return m, nil

	case player.AnikotoStreamMsg:
		proxyURL := player.GlobalProxy.Register(msg.M3u8URL, msg.Referer)
		m.prevState = StateAnikotoEpSelect
		m.hasPrevState = true
		m.returnStateAfterPlayback = StateAnikotoEpSelect
		m.hasReturnState = true
		m.state = StateLoadingTorrent
		m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
		animeTitle := m.selectedAnime.Title
		if animeTitle == "" {
			animeTitle = m.currentQuery
		}
		_ = config.SaveResumeState(config.ResumeState{
			MediaType:    "anime",
			Title:        animeTitle,
			EpisodeTitle: fmt.Sprintf("Episode %s", m.anikotoSelectedEp.Num),
			MalID:        m.selectedAnime.MalID,
			AniListID:    m.selectedAnime.AniListID,
			Target:       msg.M3u8URL,
			Referer:      msg.Referer,
			SubtitleURL:  msg.SubtitleURL,
		})
		m.refreshCachedState()
		return m, tea.Batch(tea.ClearScreen, m.loadingSpinner.Tick, player.LaunchPlayer(proxyURL, "", msg.Referer, msg.SubtitleURL))

	case player.AsianShowsMsg:
		m.asianShows = msg
		m.state = StateAsianShowSelect
		m.cursor = 0
		m.dbMatchSearch = ""
		return m, nil

	case player.AsianEpisodesMsg:
		if msg.Type == "movie" {
			player.ResetSkipTimestamps()
			m.prevState = StateAsianShowSelect
			m.hasPrevState = true
			m.returnStateAfterPlayback = StateAsianShowSelect
			m.hasReturnState = true
			m.state = StateLoading
			m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
			return m, tea.Batch(m.loadingSpinner.Tick, player.FetchAsianStreamCmd(msg.WatchURL))
		}
		m.asianEpisodes = msg.Eps
		m.asianWatchURL = msg.WatchURL
		m.state = StateAsianEpSelect
		m.dbMatchSearch = ""
		m.cursor = firstUnwatchedIndex(len(m.asianEpisodes), func(i int) bool {
			return config.IsEpisodeWatched(fmt.Sprintf("asian:%s:%s", m.selectedAsianShow.Title, m.asianEpisodes[i].Title))
		})
		return m, nil

	case player.AsianStreamMsg:
		player.ResetSkipTimestamps()
		if m.isTVShow {
			m.prevState = StateAsianEpSelect
			m.hasPrevState = true
			m.returnStateAfterPlayback = StateAsianEpSelect
			m.hasReturnState = true
		} else {
			m.prevState = StateAsianShowSelect
			m.hasPrevState = true
			m.returnStateAfterPlayback = StateAsianShowSelect
			m.hasReturnState = true
		}
		m.state = StateLoadingTorrent
		m.loadingSpinner = spinner.New(spinner.WithSpinner(m.loadingSpinner.Spinner), spinner.WithStyle(m.loadingSpinner.Style))
		epTitle := ""
		if m.isTVShow && m.cursor >= 0 && m.cursor < len(m.asianEpisodes) {
			epTitle = m.asianEpisodes[m.cursor].Title
		}
		_ = config.SaveResumeState(config.ResumeState{
			MediaType:    "asian",
			Title:        m.selectedAsianShow.Title,
			EpisodeTitle: epTitle,
			Target:       msg.StreamURL,
			Referer:      msg.Referer,
			SubtitleURL:  msg.SubtitleURL,
		})
		m.refreshCachedState()
		return m, tea.Batch(tea.ClearScreen, m.loadingSpinner.Tick, player.LaunchPlayer(msg.StreamURL, "", msg.Referer, msg.SubtitleURL))

	case prowlarr.TvShowsMsg:
		m.tvShows = msg
		m.state = StateTVShowSelect
		m.cursor = 0
		return m, nil

	case prowlarr.TvSeasonsMsg:
		m.tvSeasons = msg
		m.state = StateTVSeasonSelect
		m.cursor = 0
		return m, nil

	case prowlarr.TvEpisodesMsg:
		m.tvEpisodes = msg
		if len(m.tvRawFiles) > 0 {
			m.tvFiles = simplifyTVFiles(m.tvRawFiles, m.tvEpisodes)
			m.cursor = firstUnwatchedIndex(len(m.tvFiles), func(i int) bool {
				return config.IsEpisodeWatched(fmt.Sprintf("tv:%s:s%02d:%s", m.selectedShow, m.selectedSeason, m.tvFiles[i]))
			})
		}
		return m, nil

	case prowlarr.TvFilesMsg:
		m.tvRawFiles = msg
		m.tvFiles = simplifyTVFiles(msg, m.tvEpisodes)
		m.state = StateTVFileSelect
		m.tvFileSearch = ""
		m.cursor = firstUnwatchedIndex(len(m.tvFiles), func(i int) bool {
			return config.IsEpisodeWatched(fmt.Sprintf("tv:%s:s%02d:%s", m.selectedShow, m.selectedSeason, m.tvFiles[i]))
		})
		return m, nil

	case []prowlarr.Indexer:
		m.state = StateList
		m.pendingSearch = len(msg)
		var cmds []tea.Cmd
		for _, idx := range msg {
			m.groups = append(m.groups, prowlarr.IndexerGroup{ID: idx.ID, Name: idx.Name, Status: "Loading...", Order: 999})
			cmds = append(cmds, prowlarr.SearchSingleIndexer(m.currentQuery, idx.ID, m.qualityFilter, m.isTVShow, m.isAnime))
		}
		return m, tea.Batch(cmds...)

	case prowlarr.SearchResultMsg:
		m.pendingSearch--
		for i := range m.groups {
			if m.groups[i].ID == msg.IndexerID {
				seen := make(map[string]bool)
				var clean []prowlarr.ProwlarrResult
				for _, existing := range m.groups[i].Results {
					seen[strings.ToLower(existing.Title)] = true
					clean = append(clean, existing)
				}
				for _, newRes := range msg.Results {
					if !seen[strings.ToLower(newRes.Title)] {
						clean = append(clean, newRes)
						seen[strings.ToLower(newRes.Title)] = true
					}
				}
				m.groups[i].Results = clean
				sort.Slice(m.groups[i].Results, func(x, y int) bool {
					return m.groups[i].Results[x].Seeders > m.groups[i].Results[y].Seeders
				})

				if len(m.groups[i].Results) > 0 {
					if m.groups[i].Status != "Complete" {
						m.finishCounter++
						m.groups[i].Order = m.finishCounter
					}
					m.groups[i].Status = "Complete"
				} else if m.groups[i].Status != "Complete" {
					m.groups[i].Status = "No Matches"
					m.groups[i].Order = 999
				}
				break
			}
		}

		m.totalMovies = 0
		for _, g := range m.groups {
			if g.Status == "Complete" {
				m.totalMovies += len(g.Results)
			}
		}
		sort.Slice(m.groups, func(i, j int) bool {
			score := func(status string) int {
				if status == "Complete" {
					return 1
				}
				if status == "Loading..." {
					return 2
				}
				return 3
			}
			sI, sJ := score(m.groups[i].Status), score(m.groups[j].Status)
			if sI != sJ {
				return sI < sJ
			}
			if sI == 1 {
				return m.groups[i].Order < m.groups[j].Order
			}
			return m.groups[i].Name < m.groups[j].Name
		})
		return m, nil
	}

	var cmd tea.Cmd
	if m.state == StateSearch {
		m.textInput, cmd = m.textInput.Update(msg)
	} else if m.state == StateSetupAPIKey {
		m.setupInput, cmd = m.setupInput.Update(msg)
	}
	return m, cmd
}

func extractEpisodeNum(f string) int {
	re := regexp.MustCompile(`(?i)(?:s\d{1,2}[. _-]*e|\d{1,2}x|episode[. _-]*|ep[. _-]*|e)\s*0*(\d{1,3})\b`)
	match := re.FindStringSubmatch(f)
	if len(match) > 1 {
		if n, err := strconv.Atoi(match[1]); err == nil {
			return n
		}
	}
	return 999999
}

func cleanEpisodeNameFromFilename(filename string) string {
	base := strings.TrimSpace(filename)
	if strings.HasSuffix(base, ")") {
		if idx := strings.LastIndex(base, "("); idx > 0 {
			base = strings.TrimSpace(base[:idx])
		}
	}
	if idx := strings.LastIndexAny(base, "/\\"); idx >= 0 {
		base = base[idx+1:]
	}
	if idx := strings.LastIndex(base, "."); idx >= 0 {
		base = base[:idx]
	}

	reMarker := regexp.MustCompile(`(?i)(?:s\d{1,2}[. _-]*e\d{1,3}|\b\d{1,2}x\d{1,3}\b|episode[. _-]*\d{1,3}|ep[. _-]*\d{1,3}|\be\d{1,3}\b)`)
	loc := reMarker.FindStringIndex(base)
	titlePart := base
	if loc != nil {
		titlePart = base[loc[1]:]
	}

	reBracket := regexp.MustCompile(`(?i)\[[^\]]*\]|\([^\)]*\)`)
	titlePart = reBracket.ReplaceAllString(titlePart, " ")
	titlePart = strings.ReplaceAll(titlePart, ".", " ")
	titlePart = strings.ReplaceAll(titlePart, "_", " ")

	reCutoff := regexp.MustCompile(`(?i)\b(?:1080p|720p|4k|2160p|480p|bluray|blu-ray|bdrip|brrip|web-dl|webdl|webrip|web|hdtv|hdrip|dvdrip|dvd|x265|x264|hevc|h264|h265|avc|10bit|8bit|aac|ac3|dts|dts-hd|truehd|ddp|dd5\.1|dual|multi|esub|sub|repack|proper|remux|fs\d+|joy|rovers|qxr|utr|rartv|eztv|yts)\b`)
	if cutLoc := reCutoff.FindStringIndex(titlePart); cutLoc != nil {
		titlePart = titlePart[:cutLoc[0]]
	}

	titlePart = strings.Trim(titlePart, " -_:")
	return strings.Join(strings.Fields(titlePart), " ")
}

func isCommentaryOrExtra(filename string) bool {
	re := regexp.MustCompile(`(?i)\b(?:commentary|audio[._ -]*commentary)\b|\([cC]\)(?:\.[a-zA-Z0-9]+)?$|\([cC]\)\s|\([cC]\)`)
	return re.MatchString(filename)
}

func simplifyTVFiles(files []string, episodes []prowlarr.TVMazeEpisode) []string {
	var simplified []string
	epMap := make(map[int]string)
	for _, ep := range episodes {
		if ep.Name != "" {
			epMap[ep.Number] = ep.Name
		}
	}

	re := regexp.MustCompile(`(?i)(?:s\d{1,2}[. _-]*e|\b\d{1,2}x|episode[. _-]*|ep[. _-]*|\be)\s*0*(\d{1,3})\b`)

	seenEpisodes := make(map[int]int)
	seenRawFilenames := make(map[int]string)
	var matchedEpisodes []string
	var nonMatched []string

	for _, f := range files {
		fields := strings.Fields(f)
		if len(fields) < 2 {
			continue
		}
		idxStr := fields[0]
		filename := strings.TrimSpace(f[len(idxStr):])

		if prowlarr.IsJunkOrNonVideo(filename) {
			continue
		}

		match := re.FindStringSubmatch(filename)
		if len(match) > 1 {
			epNum, _ := strconv.Atoi(match[1])
			title, ok := epMap[epNum]
			if !ok || title == "" {
				title = cleanEpisodeNameFromFilename(filename)
			}
			var entry string
			if title != "" {
				entry = fmt.Sprintf("%s Ep %02d %s", idxStr, epNum, title)
			} else {
				entry = fmt.Sprintf("%s Ep %02d", idxStr, epNum)
			}

			if existingIdx, exists := seenEpisodes[epNum]; exists {
				prevRaw := seenRawFilenames[epNum]
				if isCommentaryOrExtra(prevRaw) && !isCommentaryOrExtra(filename) {
					matchedEpisodes[existingIdx] = entry
					seenRawFilenames[epNum] = filename
				}
				continue
			}

			seenEpisodes[epNum] = len(matchedEpisodes)
			seenRawFilenames[epNum] = filename
			matchedEpisodes = append(matchedEpisodes, entry)
			continue
		}

		nonMatched = append(nonMatched, f)
	}

	if len(matchedEpisodes) > 0 {
		simplified = matchedEpisodes
	} else {
		seenNM := make(map[string]bool)
		for _, nm := range nonMatched {
			if !seenNM[nm] {
				seenNM[nm] = true
				simplified = append(simplified, nm)
			}
		}
	}

	sort.SliceStable(simplified, func(i, j int) bool {
		epI := extractEpisodeNum(simplified[i])
		epJ := extractEpisodeNum(simplified[j])
		if epI != epJ {
			return epI < epJ
		}
		return simplified[i] < simplified[j]
	})

	return simplified
}

func (m Model) updateTVFileCursor() Model {
	if m.tvFileSearch == "" {
		return m
	}
	files := filteredTVFiles(m)
	searchNum, err := strconv.Atoi(m.tvFileSearch)
	if err == nil {
		for i, f := range files {
			if extractEpisodeNum(f) == searchNum {
				m.cursor = i
				return m
			}
		}
	}
	searchPadded := fmt.Sprintf("Ep %02d", searchNum)
	searchPlain := fmt.Sprintf("Ep %s", m.tvFileSearch)
	for i, f := range files {
		lower := strings.ToLower(f)
		if strings.Contains(lower, strings.ToLower(searchPadded)) || strings.Contains(lower, strings.ToLower(searchPlain)) {
			m.cursor = i
			return m
		}
	}
	return m
}

func (m Model) updateDBMatchCursor() Model {
	if m.dbMatchSearch == "" {
		m.cursor = 0
		return m
	}
	idx, err := strconv.Atoi(m.dbMatchSearch)
	if err == nil {
		target := idx - 1 // 1-based index
		maxIdx := 0
		if m.state == StateMovieSelect {
			maxIdx = len(filteredMovies(m)) - 1
		} else if m.state == StateTVShowSelect {
			maxIdx = len(filteredTVShows(m)) - 1
		} else if m.state == StateAnimeSelect {
			maxIdx = len(filteredAnime(m)) - 1
		} else if m.state == StateAnikotoShowSelect {
			maxIdx = len(filteredAnikotoShows(m)) - 1
		} else if m.state == StateAnikotoEpSelect {
			maxIdx = len(filteredAnikotoEps(m)) - 1
		} else if m.state == StateAsianShowSelect {
			maxIdx = len(filteredAsianShows(m)) - 1
		} else if m.state == StateAsianEpSelect {
			maxIdx = len(filteredAsianEps(m)) - 1
		}

		if target < 0 {
			target = 0
		}
		if target > maxIdx {
			target = maxIdx
		}
		m.cursor = target
	}
	return m
}

func startAutoInstallCmd(progressChan chan string) tea.Cmd {
	return func() tea.Msg {
		err := sysutil.AutoInstallDependencies(func(status string) {
			select {
			case progressChan <- status:
			default:
			}
		})
		close(progressChan)
		return InstallFinishedMsg{Err: err}
	}
}

func waitForInstallProgress(sub <-chan string) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-sub
		if !ok {
			return nil
		}
		return InstallProgressMsg{Step: msg}
	}
}
