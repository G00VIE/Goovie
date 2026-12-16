package tui

import (
	"context"
	"image"
	"math/rand"
	"time"

	"bubble-stream/internal/config"
	"bubble-stream/internal/player"
	"bubble-stream/internal/prowlarr"
	"bubble-stream/internal/sysutil"
	"bubble-stream/internal/updater"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

var appVersion = "dev"

// SetAppVersion passes the build version from main into the TUI for gentle update notices.
func SetAppVersion(v string) {
	if v != "" {
		appVersion = v
	}
}

var LoadingPhrases = []string{
	"Brewing coffee...",
	"Making a sandwich...",
	"Petting the kittens...",
	"Watering the plants...",
	"Flipping the cassette...",
	"Dusting off the terminal...",
	"Warming up the server...",
	"I have a plan...",
	"You're a good man aurthur morgan...",
	"Seeking paleblood...",
	"Synchronizing...",
	"Calibrating the Animus...",
	"Praising the sun...",
	"Hey, you're finally awake...",
	"Loading graphical mods...",
	"I'm Pickle Rick!",
	"Wubba lubba dub dub...",
	"Bird up!",
	"Time to deliver a pizza ball...",
	"Who killed Hannibal?",
	"Show me what you got...",
	"Waking up Manager Kim...",
	"Regressing to chapter 1...",
	"Hiding my power level...",
	"Awakening S-Class skills...",
	"Drawing a magic seal...",
	"Limit release...",
	"Domain expansion...",
}

type LoadingTickMsg time.Time

func tickLoadingText() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
		return LoadingTickMsg(t)
	})
}

const (
	StateFrontPage = iota
	StateModeSelect
	StateOriginSelect
	StateAnimeTypeSelect
	StateSearch
	StateLoading
	StateMovieSelect
	StateTVShowSelect
	StateTVSeasonSelect
	StateQuality
	StateList
	StateTVFileSelect
	StateAnimeSelect
	StateAnikotoShowSelect
	StateAnikotoEpSelect
	StateAnikotoModeSelect
	StateAsianShowSelect
	StateAsianEpSelect

	StateCheckingAPIKey
	StateSetupAPIKey
	StateLoadingTorrent
	StateSystemHealthCheck
	StateInstallingDependencies
	StateHistory
)

const (
	SortBySeeders = iota
	SortBySizeAsc
	SortBySizeDesc
	SortByHEVC
)

type APIKeyStatusMsg struct {
	Found bool
}

type UpdateAvailableMsg struct {
	Info *updater.UpdateInfo
}

type SystemHealthMsg struct {
	Health sysutil.SystemHealth
}

type InstallProgressMsg struct {
	Step string
}

type InstallFinishedMsg struct {
	Err error
}

type renderRow struct {
	text     string
	isTarget bool
}

type Model struct {
	state           int
	prevState       int
	hasPrevState    bool
	terminalHeight  int
	terminalWidth   int
	err             error
	statusMessage   string
	isTVShow        bool
	isAnime         bool
	textInput       textinput.Model
	currentQuery    string
	dbMatchSearch   string
	cursor          int
	animeTypeFilter string
	imgMovies       image.Image
	imgTVShows      image.Image
	imgAnime        image.Image
	imgDexter       image.Image
	imgAsian        image.Image

	cinemetaMovies     []prowlarr.CinemetaMovie
	selectedMovieTitle string
	selectedImdbID     string
	tvShows            []prowlarr.TVMazeShow
	tvSeasons          []prowlarr.TVMazeSeason
	tvEpisodes         []prowlarr.TVMazeEpisode
	tvFiles            []string
	tvRawFiles         []string
	tvFileSearch       string
	selectedShow       string
	selectedSeason     int
	selectedSeasonID   int
	selectedMagnet     string
	groups             []prowlarr.IndexerGroup
	totalMovies        int
	qualityFilter      string
	pendingSearch      int
	finishCounter      int

	animeList         []prowlarr.JikanAnime
	selectedAnime     prowlarr.JikanAnime
	anikotoShows      []player.ShowResult
	anikotoEpisodes   []player.EpisodeResult

	anikotoWatchURL   string
	anikotoSelectedEp player.EpisodeResult
	anikotoMode       string

	isAsian           bool
	asianShows        []player.AsianShow
	asianEpisodes     []player.AsianEpisode
	selectedAsianShow player.AsianShow
	asianWatchURL     string

	returnStateAfterPlayback int
	hasReturnState           bool
	cachedResume             *config.ResumeState
	resumeLoaded             bool
	historyEntries           []config.HistoryEntry
	historyLoaded            bool
	cachedCacheBytes         int64
	cacheSizeLoaded          bool

	setupInput     textinput.Model
	filterInput    textinput.Model
	filterInit     bool
	filterActive   bool
	filterText     string
	sortMode       int
	loadingSpinner spinner.Model

	cachedTitle      string
	cachedFrontTitle string
	cacheMovies      map[int]map[bool]string
	cacheTV          map[int]map[bool]string
	cacheAnime       map[int]map[bool]string
	activeWCell      int
	loadingPhrase    string

	updateInfo      *updater.UpdateInfo
	health          sysutil.SystemHealth
	installProgress string
	installErr      error
	installComplete bool
	installChan     chan string
}

func (m *Model) refreshCachedState() {
	if rs, err := config.LoadResumeState(); err == nil && rs != nil && rs.Target != "" {
		m.cachedResume = rs
	} else {
		m.cachedResume = nil
	}
	m.resumeLoaded = true

	sz, _ := config.GetTorrentCacheSize()
	m.cachedCacheBytes = sz
	m.cacheSizeLoaded = true

	hist, _ := config.LoadHistory()
	m.historyEntries = hist
	m.historyLoaded = true
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.loadingSpinner.Tick, checkSystemHealthCmd(), checkUpdateCmd(), tickLoadingText())
}

func checkUpdateCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		info, err := updater.CheckForUpdate(ctx, appVersion)
		if err != nil || info == nil || !info.Available {
			return nil
		}
		return UpdateAvailableMsg{Info: info}
	}
}

func checkSystemHealthCmd() tea.Cmd {
	return func() tea.Msg {
		config.InitConfig()
		health := sysutil.CheckSystemHealth()
		return SystemHealthMsg{Health: health}
	}
}

// NewModel handles creation with existing state. It will be initialized from main.go
func NewModel(ti textinput.Model, setupInput textinput.Model, s spinner.Model, imgMovies image.Image, imgTVShows image.Image, imgAnime image.Image, cachedTitle string, cachedFrontTitle string, cacheMovies map[int]map[bool]string, cacheTV map[int]map[bool]string, cacheAnime map[int]map[bool]string) Model {
	fi := textinput.New()
	fi.Placeholder = "Type to filter..."
	return Model{
		state:            StateCheckingAPIKey,
		cursor:           1, // Default to TV SHOWS
		textInput:        ti,
		setupInput:       setupInput,
		filterInput:      fi,
		filterInit:       true,
		loadingSpinner:   s,
		imgMovies:        imgMovies,
		imgTVShows:       imgTVShows,
		imgAnime:         imgAnime,
		cachedTitle:      cachedTitle,
		cachedFrontTitle: cachedFrontTitle,
		cacheMovies:      cacheMovies,
		cacheTV:          cacheTV,
		cacheAnime:       cacheAnime,
		activeWCell:      50,
		loadingPhrase:    LoadingPhrases[rand.Intn(len(LoadingPhrases))],
	}
}
