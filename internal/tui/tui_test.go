package tui

import (
	"image/color"
	"os"
	"strings"
	"testing"

	"bubble-stream/internal/config"
	"bubble-stream/internal/player"
	"bubble-stream/internal/prowlarr"
	"bubble-stream/internal/sysutil"
	"bubble-stream/internal/updater"
	tea "github.com/charmbracelet/bubbletea"
)

// simpleRGBA implements color.Color for testing luminance
type simpleRGBA struct {
	r, g, b, a uint32
}

func (c simpleRGBA) RGBA() (uint32, uint32, uint32, uint32) {
	return c.r, c.g, c.b, c.a
}

func colorFromRGBA(r, g, b uint8) color.Color {
	return simpleRGBA{
		r: uint32(r) << 8,
		g: uint32(g) << 8,
		b: uint32(b) << 8,
		a: uint32(255) << 8,
	}
}

// --- simplifyTVFiles tests ---

func TestSimplifyTVFiles_BasicMatch(t *testing.T) {
	files := []string{
		"0  showname.s01e01.1080p.mkv",
		"1  showname.s01e02.1080p.mkv",
		"2  showname.s01e03.1080p.mkv",
	}
	episodes := []prowlarr.TVMazeEpisode{
		{Number: 1, Name: "Pilot"},
		{Number: 2, Name: "Chapter Two"},
		{Number: 3, Name: "Chapter Three"},
	}

	result := simplifyTVFiles(files, episodes)

	if len(result) != 3 {
		t.Fatalf("expected 3 results, got %d", len(result))
	}

	// Episode 1 should be renamed to Ep 01 format
	if !contains(result, "0 Ep 01 Pilot") {
		t.Errorf("expected episode 1 to be renamed, got files: %v", result)
	}
	if !contains(result, "1 Ep 02 Chapter Two") {
		t.Errorf("expected episode 2 to be renamed, got files: %v", result)
	}
	if !contains(result, "2 Ep 03 Chapter Three") {
		t.Errorf("expected episode 3 to be renamed, got files: %v", result)
	}
}

func TestSimplifyTVFiles_CaseInsensitive(t *testing.T) {
	files := []string{
		"0  Show.S01E01.mkv",
		"1  SHOW.S01E02.MKV",
	}
	episodes := []prowlarr.TVMazeEpisode{
		{Number: 1, Name: "First"},
		{Number: 2, Name: "Second"},
	}

	result := simplifyTVFiles(files, episodes)

	if len(result) != 2 {
		t.Fatalf("expected 2 results, got %d", len(result))
	}
	if !contains(result, "0 Ep 01 First") {
		t.Errorf("case insensitive match failed, got: %v", result)
	}
}

func TestSimplifyTVFiles_EpPrefix(t *testing.T) {
	files := []string{
		"0  show.ep01.1080p.mkv",
	}
	episodes := []prowlarr.TVMazeEpisode{
		{Number: 1, Name: "Beginnings"},
	}

	result := simplifyTVFiles(files, episodes)

	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	if !contains(result, "0 Ep 01 Beginnings") {
		t.Errorf("ep prefix match failed, got: %v", result)
	}
}

func TestSimplifyTVFiles_ZeroPadded(t *testing.T) {
	files := []string{
		"0  show.s01e001.1080p.mkv",
	}
	episodes := []prowlarr.TVMazeEpisode{
		{Number: 1, Name: "Start"},
	}

	result := simplifyTVFiles(files, episodes)

	if !contains(result, "0 Ep 01 Start") {
		t.Errorf("zero-padded episode match failed, got: %v", result)
	}
}

func TestSimplifyTVFiles_NoMatch(t *testing.T) {
	files := []string{
		"0  somefile.mkv",
		"1  another.mp4",
	}
	episodes := []prowlarr.TVMazeEpisode{
		{Number: 1, Name: "Pilot"},
	}

	result := simplifyTVFiles(files, episodes)

	// Files without episode patterns should be returned as-is
	if len(result) != 2 {
		t.Fatalf("expected 2 results (unchanged), got %d", len(result))
	}
	if result[0] != "0  somefile.mkv" {
		t.Errorf("non-matching file should be unchanged, got: %s", result[0])
	}
}

func TestSimplifyTVFiles_NoEpisodes(t *testing.T) {
	files := []string{
		"0  show.s01e01.1080p.mkv",
	}

	result := simplifyTVFiles(files, nil)

	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	// With no episode metadata and no name in file, cleans to Ep 01
	if result[0] != "0 Ep 01" {
		t.Errorf("file should be cleaned to Ep 01 with no episode data, got: %s", result[0])
	}
}

func TestSimplifyTVFiles_RawFilenameCleanFallback(t *testing.T) {
	files := []string{
		"0  Friends Season 4  (1080p BD x265 10bit FS81 Joy)/Friends S04E01 The One with the Jellyfish (1080p BD x265 10bit FS81 Joy).mkv",
		"1  Friends.S04E02.The.One.With.The.Cat.1080p.BluRay.x264-ROVERS.mkv",
	}

	result := simplifyTVFiles(files, nil)

	if len(result) != 2 {
		t.Fatalf("expected 2 results, got %d", len(result))
	}
	if result[0] != "0 Ep 01 The One with the Jellyfish" {
		t.Errorf("expected clean jellyfish title, got: %s", result[0])
	}
	if result[1] != "1 Ep 02 The One With The Cat" {
		t.Errorf("expected clean cat title, got: %s", result[1])
	}
}

func TestSimplifyTVFiles_FiltersJunkInstallers(t *testing.T) {
	files := []string{
		"0  Friends.S04E01.1080p.mkv",
		"1  Friends.S04E02.1080p.mkv",
		"2  Ninite K-Lite Codec Pack Unattended Silent Installer and Updater.exe",
		"3  Friends.S04.sample.mkv",
		"4  Ninite K-Lite Codecs Unattended Silent Installer and Updater.website (1.2 KB)",
	}

	result := simplifyTVFiles(files, nil)

	if len(result) != 2 {
		t.Fatalf("expected 2 episodes after filtering junk, got %d: %v", len(result), result)
	}
	if !contains(result, "0 Ep 01") || !contains(result, "1 Ep 02") {
		t.Errorf("expected episodes 1 and 2 to remain, got %v", result)
	}
}

func TestSimplifyTVFiles_WebTorrentOutputWithSizes(t *testing.T) {
	files := []string{
		"0  Friends Season 4 (1080p BD x265 10bit FS81 Joy)/Friends S04E01 The One with the Jellyfish (1080p BD x265 10bit FS81 Joy).mkv (245.3 MB)",
		"1  Friends Season 4 (1080p BD x265 10bit FS81 Joy)/Friends S04E02 The One with the Cat (1080p BD x265 10bit FS81 Joy).mkv (210.1 MB)",
		"24 Ninite K-Lite Codecs Unattended Silent Installer and Updater.website (1.2 KB)",
	}

	result := simplifyTVFiles(files, nil)

	if len(result) != 2 {
		t.Fatalf("expected 2 episodes, got %d: %v", len(result), result)
	}
	if result[0] != "0 Ep 01 The One with the Jellyfish" {
		t.Errorf("unexpected ep 1 result: %s", result[0])
	}
	if result[1] != "1 Ep 02 The One with the Cat" {
		t.Errorf("unexpected ep 2 result: %s", result[1])
	}
}

func TestSimplifyTVFiles_DeduplicatesEpisodes(t *testing.T) {
	files := []string{
		"10 Friends S04E11 The One With Phoebe's Uterus (1080p Joy).mkv",
		"11 Friends S04E12 The One With the Embryos (1080p Joy).mkv",
		"12 Friends S04E12 The One With the Embryos (1080p Joy) (C).mkv",
		"13 Friends S04E13 The One With Rachel's Crush (1080p Joy).mkv",
	}

	result := simplifyTVFiles(files, nil)

	if len(result) != 3 {
		t.Fatalf("expected 3 episodes after deduplication, got %d: %v", len(result), result)
	}
	if result[0] != "10 Ep 11 The One With Phoebe's Uterus" {
		t.Errorf("expected ep 11, got: %s", result[0])
	}
	if result[1] != "11 Ep 12 The One With the Embryos" {
		t.Errorf("expected ep 12, got: %s", result[1])
	}
	if result[2] != "13 Ep 13 The One With Rachel's Crush" {
		t.Errorf("expected ep 13, got: %s", result[2])
	}
}

func TestSimplifyTVFiles_PrefersStandardOverCommentary(t *testing.T) {
	// Commentary comes first in files, standard comes second
	files := []string{
		"11 Friends S04E12 The One With the Embryos (1080p Joy) (C).mkv",
		"12 Friends S04E12 The One With the Embryos (1080p Joy).mkv",
	}

	result := simplifyTVFiles(files, nil)

	if len(result) != 1 {
		t.Fatalf("expected 1 episode after deduplication, got %d: %v", len(result), result)
	}
	// Index should be 12 because standard version replaced commentary version
	if !strings.HasPrefix(result[0], "12 Ep 12") {
		t.Errorf("expected standard file index 12 to replace commentary, got: %s", result[0])
	}
}

func TestSimplifyTVFiles_EmptyInput(t *testing.T) {
	result := simplifyTVFiles([]string{}, []prowlarr.TVMazeEpisode{})
	if len(result) != 0 {
		t.Errorf("expected empty result for empty input, got %d items", len(result))
	}
}

func TestSimplifyTVFiles_AscendingOrderSort(t *testing.T) {
	files := []string{
		"0  Friends.S01E17.1080p.mkv",
		"1  Friends.S01E01.1080p.mkv",
		"2  Friends.S01E02.1080p.mkv",
		"3  Friends.S01E23.1080p.mkv",
		"4  Friends.S01E05.1080p.mkv",
	}
	episodes := []prowlarr.TVMazeEpisode{
		{Number: 1, Name: "The One Where Monica Gets a Roommate"},
		{Number: 2, Name: "The One with the Sonogram at the End"},
		{Number: 5, Name: "The One with the East German Laundry Detergent"},
		{Number: 17, Name: "The One with the Two Parts, Part 2"},
		{Number: 23, Name: "The One with the Birth"},
	}

	result := simplifyTVFiles(files, episodes)

	expectedOrder := []string{
		"1 Ep 01 The One Where Monica Gets a Roommate",
		"2 Ep 02 The One with the Sonogram at the End",
		"4 Ep 05 The One with the East German Laundry Detergent",
		"0 Ep 17 The One with the Two Parts, Part 2",
		"3 Ep 23 The One with the Birth",
	}

	if len(result) != len(expectedOrder) {
		t.Fatalf("expected %d results, got %d", len(expectedOrder), len(result))
	}

	for i, expected := range expectedOrder {
		if result[i] != expected {
			t.Errorf("item %d mismatch:\nexpected: %s\ngot:      %s", i, expected, result[i])
		}
	}
}


// --- view helper tests ---

func TestCenterStr(t *testing.T) {
	tests := []struct {
		input string
		width int
	}{
		{"hello", 10},
		{"hi", 5},
		{"longer than width", 5},
		{"exact", 5},
	}

	for _, tt := range tests {
		result := centerStr(tt.input, tt.width)
		// centerStr left-pads with (width-len(s))/2 spaces, prepending them to s
		if len(tt.input) >= tt.width {
			// Input is at least as wide as width → returned unchanged
			if result != tt.input {
				t.Errorf("centerStr(%q, %d) = %q, want %q (unchanged)", tt.input, tt.width, result, tt.input)
			}
			continue
		}
		// Otherwise, it should be the input prefixed with some padding spaces
		pad := (tt.width - len(tt.input)) / 2
		expected := strings.Repeat(" ", pad) + tt.input
		if result != expected {
			t.Errorf("centerStr(%q, %d) = %q, want %q", tt.input, tt.width, result, expected)
		}
	}
}

func TestCenterStr_ShorterThanInput(t *testing.T) {
	result := centerStr("hello", 3)
	if result != "hello" {
		t.Errorf("centerStr should return input unchanged when shorter, got %q", result)
	}
}

func TestCenterStr_EqualLength(t *testing.T) {
	result := centerStr("abc", 3)
	if result != "abc" {
		t.Errorf("centerStr should return input unchanged when equal, got %q", result)
	}
}

func TestCenterStr_ExactPadding(t *testing.T) {
	// centerStr prepends (width-len(s))/2 spaces to the input.
	// For "a" (len 1) at width 5: pad = (5-1)/2 = 2 → "  a" (len 3)
	result := centerStr("a", 5)
	expected := "  a"
	if result != expected {
		t.Errorf("centerStr(\"a\", 5) = %q, want %q", result, expected)
	}
}

// --- renderDatabaseMatchCamera ---

func TestRenderDatabaseMatchCamera_Basic(t *testing.T) {
	items := [][2]string{
		{"Movie One", "2024"},
		{"Movie Two", "2023"},
		{"Movie Three", "2022"},
	}

	result := renderDatabaseMatchCamera("SELECT DATABASE MATCH", items, 0, "")

		if result == "" {
			t.Error("renderDatabaseMatchCamera should return non-empty string")
		}
		// Should contain cursor position indicator
		if !strings.Contains(result, "1 / 3") {
		t.Error("should contain '1 / 3' counter")
	}
}

func TestRenderDatabaseMatchCamera_WithSearch(t *testing.T) {
	items := [][2]string{
		{"Movie One", "2024"},
	}

	result := renderDatabaseMatchCamera("SELECT DATABASE MATCH", items, 0, "1")

	if result == "" {
		t.Error("should return non-empty with search string")
	}
}

func TestRenderDatabaseMatchCamera_Empty(t *testing.T) {
	items := [][2]string{}

	result := renderDatabaseMatchCamera("TITLE", items, 0, "")
	// Should still produce header at minimum
	if result == "" {
		t.Error("should return non-empty even with empty items")
	}
}

// --- renderMenuCamera ---

func TestRenderMenuCamera_Basic(t *testing.T) {
	items := []string{"Option A", "Option B", "Option C"}

	result := renderMenuCamera(items, 1, 30, "Choose:")

	if result == "" {
		t.Error("renderMenuCamera should return non-empty string")
	}
}

func TestRenderMenuCamera_SingleItem(t *testing.T) {
	items := []string{"Only Option"}

	result := renderMenuCamera(items, 0, 20, "Pick:")

	if result == "" {
		t.Error("should work with single item")
	}
}

// --- LoadingPhrases ---

func TestLoadingPhrases_NotEmpty(t *testing.T) {
	if len(LoadingPhrases) == 0 {
		t.Error("LoadingPhrases should not be empty")
	}
}

// --- State constants ---

func TestStateConstants_Unique(t *testing.T) {
	states := map[int]bool{
		StateFrontPage:       true,
		StateModeSelect:     true,
		StateOriginSelect:   true,
		StateAnimeTypeSelect: true,
		StateSearch:          true,
		StateLoading:         true,
		StateMovieSelect:     true,
		StateTVShowSelect:    true,
		StateTVSeasonSelect:  true,
		StateQuality:         true,
		StateList:            true,
		StateTVFileSelect:    true,
		StateAnimeSelect:     true,
		StateAnikotoShowSelect: true,
		StateAnikotoEpSelect: true,
		StateAnikotoModeSelect: true,
		StateAsianShowSelect: true,
		StateAsianEpSelect:   true,
		StateCheckingAPIKey:  true,
		StateSetupAPIKey:     true,
		StateLoadingTorrent:  true,
	}

	if len(states) != 21 {
		t.Errorf("expected 21 unique state constants, got %d", len(states))
	}
}

// --- updateDBMatchCursor tests ---

func TestUpdateDBMatchCursor_MovieSelect(t *testing.T) {
	m := Model{
		state:          StateMovieSelect,
		cursor:         0,
		cinemetaMovies: make([]prowlarr.CinemetaMovie, 10),
		dbMatchSearch:  "5",
	}

	m = m.updateDBMatchCursor()
	// "5" => target = 5-1 = 4
	if m.cursor != 4 {
		t.Errorf("expected cursor=4, got %d", m.cursor)
	}
}

func TestUpdateDBMatchCursor_OutOfBounds(t *testing.T) {
	m := Model{
		state:          StateMovieSelect,
		cursor:         0,
		cinemetaMovies: make([]prowlarr.CinemetaMovie, 3),
		dbMatchSearch:  "99",
	}

	m = m.updateDBMatchCursor()
	// Should clamp to maxIdx = 2
	if m.cursor != 2 {
		t.Errorf("expected cursor clamped to 2, got %d", m.cursor)
	}
}

func TestUpdateDBMatchCursor_Zero(t *testing.T) {
	m := Model{
		state:          StateMovieSelect,
		cursor:         5,
		cinemetaMovies: make([]prowlarr.CinemetaMovie, 10),
		dbMatchSearch:  "0",
	}

	m = m.updateDBMatchCursor()
	// "0" => target = -1, clamped to 0
	if m.cursor != 0 {
		t.Errorf("expected cursor clamped to 0, got %d", m.cursor)
	}
}

func TestUpdateDBMatchCursor_EmptySearch(t *testing.T) {
	m := Model{
		cursor:        5,
		dbMatchSearch: "",
	}

	m = m.updateDBMatchCursor()
	if m.cursor != 0 {
		t.Errorf("empty search should reset cursor to 0, got %d", m.cursor)
	}
}

func TestUpdateDBMatchCursor_NonNumeric(t *testing.T) {
	m := Model{
		cursor:        2,
		dbMatchSearch: "abc",
		cinemetaMovies: make([]prowlarr.CinemetaMovie, 5),
		state:         StateMovieSelect,
	}

	m = m.updateDBMatchCursor()
	// Non-numeric should leave cursor unchanged (strconv.Atoi fails)
	if m.cursor != 2 {
		t.Errorf("non-numeric search should not change cursor, got %d", m.cursor)
	}
}

// --- updateTVFileCursor tests ---

func TestUpdateTVFileCursor_Basic(t *testing.T) {
	m := Model{
		tvFiles: []string{
			"0 Episode 1: Pilot",
			"1 Episode 2: Chapter Two",
			"2 Episode 3: Chapter Three",
		},
		tvFileSearch: "2",
	}

	m = m.updateTVFileCursor()
	// "2" builds "Episode 2:" which matches the SECOND entry (index 1)
	if m.cursor != 1 {
		t.Errorf("expected cursor=1 (the 'Episode 2:' entry), got %d", m.cursor)
	}
}

func TestUpdateTVFileCursor_MatchesEpisode3(t *testing.T) {
	m := Model{
		tvFiles: []string{
			"0 Episode 1: Pilot",
			"1 Episode 2: Chapter Two",
			"2 Episode 3: Chapter Three",
		},
		tvFileSearch: "3",
	}

	m = m.updateTVFileCursor()
	// "3" builds "Episode 3:" which matches the THIRD entry (index 2)
	if m.cursor != 2 {
		t.Errorf("expected cursor=2 (the 'Episode 3:' entry), got %d", m.cursor)
	}
}

func TestUpdateTVFileCursor_NoMatch(t *testing.T) {
	m := Model{
		tvFiles:      []string{"0 Episode 1: Pilot"},
		tvFileSearch: "9",
		cursor:       0,
	}

	m = m.updateTVFileCursor()
	// Should remain unchanged when no match
	if m.cursor != 0 {
		t.Errorf("expected cursor=0 when no match, got %d", m.cursor)
	}
}

func TestUpdateTVFileCursor_EmptySearch(t *testing.T) {
	m := Model{
		tvFiles:      []string{"0 Episode 1: Pilot"},
		tvFileSearch: "",
		cursor:       5,
	}

	m = m.updateTVFileCursor()
	if m.cursor != 5 {
		t.Errorf("empty search should not change cursor, got %d", m.cursor)
	}
}

// --- helper ---

func contains(slice []string, s string) bool {
	for _, item := range slice {
		if item == s {
			return true
		}
	}
	return false
}

// --- luminance ---

func TestLuminance_Black(t *testing.T) {
	// Black = 0 luminance
	l := luminance(colorFromRGBA(0, 0, 0))
	if l != 0 {
		t.Errorf("black luminance should be 0, got %f", l)
	}
}

func TestLuminance_White(t *testing.T) {
	l := luminance(colorFromRGBA(255, 255, 255))
	if l != 255 {
		t.Errorf("white luminance should be 255, got %f", l)
	}
}

func TestLuminance_Red(t *testing.T) {
	l := luminance(colorFromRGBA(255, 0, 0))
	if l < 75 || l > 77 {
		t.Errorf("red luminance should be ~76.245, got %f", l)
	}
}

func TestLuminance_GreenDominant(t *testing.T) {
	// Green channel has highest weight (0.587)
	l := luminance(colorFromRGBA(0, 255, 0))
	if l < 149 || l > 150 {
		t.Errorf("green luminance should be ~149.685, got %f", l)
	}
}

func TestRenderSystemHealthCheck_AllMissing(t *testing.T) {
	m := Model{
		state:          StateSystemHealthCheck,
		terminalWidth:  100,
		terminalHeight: 30,
		health: sysutil.SystemHealth{
			HasMPV:      false,
			HasBrowser:  false,
			HasProwlarr: false,
		},
	}
	out := renderSystemHealthCheck(m)
	if !strings.Contains(out, "Western Media is a NO GO") {
		t.Errorf("expected warning about Western Media, got: %s", out)
	}
	if !strings.Contains(out, "K-Drama disabled") {
		t.Errorf("expected warning about K-Drama, got: %s", out)
	}
	if !strings.Contains(out, "Watch Anime Only") {
		t.Errorf("expected option for Anime only, got: %s", out)
	}
	if !strings.Contains(out, "Auto-install everything") {
		t.Errorf("expected auto-install action, got: %s", out)
	}
}

func TestRenderSystemHealthCheck_AllReady(t *testing.T) {
	m := Model{
		state:          StateSystemHealthCheck,
		terminalWidth:  100,
		terminalHeight: 30,
		health: sysutil.SystemHealth{
			HasMPV:      true,
			HasBrowser:  true,
			HasProwlarr: true,
			ProwlarrURL: "http://localhost:9696",
		},
	}
	out := renderSystemHealthCheck(m)
	if !strings.Contains(out, "All components installed") {
		t.Errorf("expected all components installed message, got: %s", out)
	}
	if !strings.Contains(out, "Full Access") {
		t.Errorf("expected Full Access option, got: %s", out)
	}
}

func TestRenderInstallingDependencies(t *testing.T) {
	m := Model{
		state:           StateInstallingDependencies,
		terminalWidth:   100,
		terminalHeight:  30,
		installProgress: "Configuring Prowlarr config...",
		installComplete: false,
	}
	out := renderInstallingDependencies(m)
	if !strings.Contains(out, "Configuring Prowlarr config...") {
		t.Errorf("expected install progress text, got: %s", out)
	}

	m.installComplete = true
	m.installErr = nil
	outDone := renderInstallingDependencies(m)
	if !strings.Contains(outDone, "All dependencies installed") {
		t.Errorf("expected success text when install complete, got: %s", outDone)
	}
}

func TestSystemHealthMsg_Transitions(t *testing.T) {
	m := Model{state: StateCheckingAPIKey}

	// When all ready, transitions directly to StateFrontPage
	m1, _ := m.Update(SystemHealthMsg{Health: sysutil.SystemHealth{
		HasMPV:      true,
		HasBrowser:  true,
		HasProwlarr: true,
	}})
	mod1 := m1.(Model)
	if mod1.state != StateFrontPage {
		t.Errorf("expected StateFrontPage when all ready, got: %v", mod1.state)
	}

	// When missing, transitions to StateSystemHealthCheck (prompt user with 1-click install or continue)
	m2, _ := m.Update(SystemHealthMsg{Health: sysutil.SystemHealth{
		HasMPV:      false,
		HasBrowser:  true,
		HasProwlarr: false,
	}})
	mod2 := m2.(Model)
	if mod2.state != StateSystemHealthCheck {
		t.Errorf("expected StateSystemHealthCheck when missing deps, got: %v", mod2.state)
	}
}

func TestStateFrontPage_WithResumeBanner(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	_ = config.SaveResumeState(config.ResumeState{
		MediaType:    "tv",
		Title:        "House of the Dragon",
		Season:       1,
		Episode:      1,
		EpisodeTitle: "The Heirs of the Dragon",
		Target:       "magnet:?xt=urn:btih:mockih",
		TimePos:      556.0, // 9m 16s
		Duration:     3600.0,
	})
	defer func() { _ = config.ClearResumeState() }()

	m := Model{
		state:          StateFrontPage,
		terminalWidth:  100,
		terminalHeight: 30,
		health:         sysutil.SystemHealth{HasMPV: true, HasBrowser: true, HasProwlarr: true},
	}
	out := m.View()
	if !strings.Contains(out, "CONTINUE WATCHING") {
		t.Errorf("expected View to contain CONTINUE WATCHING banner, got: %s", out)
	}
	if !strings.Contains(out, "House of the Dragon S01E01") {
		t.Errorf("expected title in banner, got: %s", out)
	}
	if !strings.Contains(out, "09:16") {
		t.Errorf("expected timestamp in banner, got: %s", out)
	}
	if !strings.Contains(out, "Press [ C ] to Resume") {
		t.Errorf("expected resume key prompt in banner, got: %s", out)
	}
}

func TestKeyHandler_ResumePlayback_FrontPage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	_ = config.SaveResumeState(config.ResumeState{
		MediaType: "movie",
		Title:     "Inception",
		Target:    "magnet:?xt=urn:btih:mockih",
		TimePos:   120.0,
	})
	defer func() { _ = config.ClearResumeState() }()

	m := Model{
		state:          StateFrontPage,
		terminalWidth:  100,
		terminalHeight: 30,
	}

	mRes, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	mod := mRes.(Model)
	if mod.state != StateLoadingTorrent {
		t.Errorf("expected StateLoadingTorrent after pressing c to resume, got: %v", mod.state)
	}
	if cmd == nil {
		t.Fatal("expected non-nil tea.Cmd for launching player")
	}
}

func TestKeyHandler_ClearTorrentCache_HealthCheck(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	m := Model{
		state:          StateSystemHealthCheck,
		terminalWidth:  100,
		terminalHeight: 30,
	}

	mRes, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	mod := mRes.(Model)
	if mod.state != StateSystemHealthCheck {
		t.Errorf("expected state to remain StateSystemHealthCheck, got: %v", mod.state)
	}
}

func TestRenderSystemHealthCheck_ShowsClearCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	m := Model{
		state:          StateSystemHealthCheck,
		terminalWidth:  100,
		terminalHeight: 30,
		health:         sysutil.SystemHealth{HasMPV: true, HasBrowser: true, HasProwlarr: true},
	}
	out := renderSystemHealthCheck(m)
	if !strings.Contains(out, "Clear Torrent Cache") {
		t.Errorf("expected Clear Torrent Cache row in health check, got: %s", out)
	}
	if !strings.Contains(out, "cached on disk") {
		t.Errorf("expected cached on disk label in health check, got: %s", out)
	}
}

func TestPlayerFinishedMsg_CrashInTVReturnsToTVFileSelect_NotMovies(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	m := Model{
		state:                    StateLoadingTorrent,
		prevState:                StateTVFileSelect,
		hasPrevState:             true,
		returnStateAfterPlayback: StateTVFileSelect,
		hasReturnState:           true,
		isTVShow:                 true,
		selectedShow:             "Breaking Bad",
		selectedSeason:           1,
		tvFiles:                  []string{"0 Ep 01 Pilot", "1 Ep 02 Cat's in the Bag"},
		cursor:                   0,
	}

	// Simulate mpv crashing
	m1, _ := m.Update(player.PlayerFinishedMsg{Err: os.ErrClosed})
	mod := m1.(Model)
	if mod.err == nil {
		t.Fatal("expected error to be captured on crash")
	}
	if mod.state != StateTVFileSelect {
		t.Fatalf("expected crash to stay in StateTVFileSelect, got %v", mod.state)
	}

	// Dismiss error with Enter -> stays in StateTVFileSelect (TV show preserved)
	m2, _ := mod.Update(tea.KeyMsg{Type: tea.KeyEnter})
	mod2 := m2.(Model)
	if mod2.err != nil {
		t.Errorf("expected error to be dismissed on Enter, got %v", mod2.err)
	}
	if mod2.state != StateTVFileSelect || !mod2.isTVShow {
		t.Errorf("expected to stay in TV show episode select, got state=%v isTVShow=%v", mod2.state, mod2.isTVShow)
	}

	// Backspace from StateTVFileSelect -> goes to StateList (still TV!) -> StateQuality (TV) -> StateTVSeasonSelect
	m3, _ := mod2.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	mod3 := m3.(Model)
	if mod3.state != StateList || !mod3.isTVShow {
		t.Errorf("expected StateList with isTVShow=true, got state=%v isTVShow=%v", mod3.state, mod3.isTVShow)
	}
	m4, _ := mod3.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	mod4 := m4.(Model)
	if mod4.state != StateQuality || !mod4.isTVShow {
		t.Errorf("expected StateQuality with isTVShow=true, got state=%v isTVShow=%v", mod4.state, mod4.isTVShow)
	}
	m5, _ := mod4.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	mod5 := m5.(Model)
	if mod5.state != StateTVSeasonSelect {
		t.Errorf("expected StateTVSeasonSelect (not Movie!), got state=%v", mod5.state)
	}
}

func TestPlayerFinishedMsg_ResumeFromFrontPageReturnsToFrontPage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	_ = config.SaveResumeState(config.ResumeState{
		MediaType: "tv",
		Title:     "Breaking Bad",
		Season:    1,
		Episode:   1,
		Target:    "magnet:?xt=urn:btih:mockih",
	})

	m := Model{
		state:          StateFrontPage,
		terminalWidth:  100,
		terminalHeight: 30,
	}

	mLaunched, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	modLaunched := mLaunched.(Model)
	if modLaunched.state != StateLoadingTorrent {
		t.Fatalf("expected StateLoadingTorrent on [c], got %v", modLaunched.state)
	}

	m1, _ := modLaunched.Update(player.PlayerFinishedMsg{Err: nil})
	mod := m1.(Model)
	if mod.state != StateFrontPage {
		t.Errorf("expected return to StateFrontPage after resuming from FrontPage, got %v", mod.state)
	}
}

func TestView_StateList_ShowsReleaseTitles(t *testing.T) {
	m := Model{
		state:          StateList,
		terminalWidth:  120,
		terminalHeight: 35,
		currentQuery:   "Inception 2010",
		qualityFilter:  "1080p",
		totalMovies:    2,
		cursor:         0,
		groups: []prowlarr.IndexerGroup{
			{
				ID:     1,
				Name:   "YTS",
				Status: "Complete",
				Results: []prowlarr.ProwlarrResult{
					{Title: "Inception.2010.1080p.BluRay.x265-PSA", Seeders: 120, Size: 2 * 1024 * 1024 * 1024, Indexer: "YTS"},
					{Title: "Inception.2010.1080p.WEB-DL.DDP5.1-NTb", Seeders: 80, Size: 8 * 1024 * 1024 * 1024, Indexer: "YTS"},
				},
			},
		},
	}
	out := m.View()
	if !strings.Contains(out, "Inception.2010.1080p.BluRay.x265-PSA") {
		t.Errorf("expected StateList to display actual release title, got:\n%s", out)
	}
	if !strings.Contains(out, "WEB-DL") {
		t.Errorf("expected StateList to display second release format, got:\n%s", out)
	}
}

func TestFilterMode_TVFilesAndList(t *testing.T) {
	m := Model{
		state:          StateTVFileSelect,
		terminalWidth:  100,
		terminalHeight: 30,
		tvFiles: []string{
			"0 Ep 01 Pilot",
			"1 Ep 02 Cat's in the Bag",
			"2 Ep 03 And the Bag's in the River",
		},
	}

	// Press '/' to activate filter
	m1, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	mod := m1.(Model)
	if !mod.filterActive {
		t.Fatal("expected filterActive to be true after pressing '/'")
	}

	// Type "river"
	for _, r := range "river" {
		mNext, _ := mod.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		mod = mNext.(Model)
	}
	if mod.filterText != "river" {
		t.Fatalf("expected filterText='river', got %q", mod.filterText)
	}
	filtered := filteredTVFiles(mod)
	if len(filtered) != 1 || filtered[0] != "2 Ep 03 And the Bag's in the River" {
		t.Fatalf("expected filteredTVFiles to match Ep 03, got %v", filtered)
	}

	// Press Enter to apply filter and exit edit mode
	m2, _ := mod.Update(tea.KeyMsg{Type: tea.KeyEnter})
	mod = m2.(Model)
	if mod.filterActive {
		t.Error("expected filterActive=false after Enter")
	}
	if mod.filterText != "river" {
		t.Error("expected filterText to remain 'river' after Enter")
	}
}

func TestFilterMode_EscClearsBeforeBack(t *testing.T) {
	m := Model{
		state:          StateTVFileSelect,
		terminalWidth:  100,
		terminalHeight: 30,
		filterText:     "pilot",
		tvFiles:        []string{"0 Ep 01 Pilot", "1 Ep 02 Other"},
	}

	// First Esc clears filter and stays on StateTVFileSelect
	m1, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	mod := m1.(Model)
	if mod.state != StateTVFileSelect {
		t.Errorf("expected first Esc to stay in StateTVFileSelect, got %v", mod.state)
	}
	if mod.filterText != "" {
		t.Errorf("expected filterText cleared, got %q", mod.filterText)
	}

	// Second Esc goes back to StateList
	m2, _ := mod.Update(tea.KeyMsg{Type: tea.KeyEsc})
	mod2 := m2.(Model)
	if mod2.state != StateList {
		t.Errorf("expected second Esc to navigate back to StateList, got %v", mod2.state)
	}
}

func TestStateList_SortModes(t *testing.T) {
	m := Model{
		state: StateList,
		groups: []prowlarr.IndexerGroup{
			{
				ID:     1,
				Name:   "Indexer",
				Status: "Complete",
				Results: []prowlarr.ProwlarrResult{
					{Title: "Movie.1080p.x264", Seeders: 100, Size: 5 * 1024 * 1024 * 1024},
					{Title: "Movie.1080p.x265-PSA", Seeders: 40, Size: 2 * 1024 * 1024 * 1024},
					{Title: "Movie.2160p.REMUX", Seeders: 10, Size: 30 * 1024 * 1024 * 1024},
				},
			},
		},
	}

	// Default: Seeders desc -> x264 (100) first
	g0, _ := filteredGroups(m)
	if g0[0].Results[0].Title != "Movie.1080p.x264" {
		t.Errorf("Seeders sort expected x264 first, got %s", g0[0].Results[0].Title)
	}

	// Press 't' -> SortBySizeAsc (2 GB first)
	m1, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	mod := m1.(Model)
	g1, _ := filteredGroups(mod)
	if g1[0].Results[0].Title != "Movie.1080p.x265-PSA" {
		t.Errorf("SizeAsc sort expected 2GB x265 first, got %s", g1[0].Results[0].Title)
	}

	// Press 't' -> SortBySizeDesc (30 GB first)
	m2, _ := mod.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	mod = m2.(Model)
	g2, _ := filteredGroups(mod)
	if g2[0].Results[0].Title != "Movie.2160p.REMUX" {
		t.Errorf("SizeDesc sort expected 30GB REMUX first, got %s", g2[0].Results[0].Title)
	}

	// Press 't' -> SortByHEVC (x265-PSA first)
	m3, _ := mod.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	mod = m3.(Model)
	g3, _ := filteredGroups(mod)
	if g3[0].Results[0].Title != "Movie.1080p.x265-PSA" {
		t.Errorf("HEVC sort expected x265-PSA first, got %s", g3[0].Results[0].Title)
	}
}

func TestUpdateAvailableMsg_SubtleFrontPageNoticeAndToggle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config.CheckUpdates = true

	m := Model{
		state:          StateFrontPage,
		terminalWidth:  100,
		terminalHeight: 30,
	}
	m1, _ := m.Update(UpdateAvailableMsg{
		Info: &updater.UpdateInfo{
			CurrentVersion: "1.1.0",
			LatestVersion:  "v1.2.0",
			Available:      true,
		},
	})
	mod := m1.(Model)
	out := mod.View()
	if !strings.Contains(out, "Update available: v1.2.0") || !strings.Contains(out, "goovie --update") {
		t.Errorf("expected subtle update notice on front page, got:\n%s", out)
	}

	mod.state = StateSystemHealthCheck
	m2, _ := mod.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	_ = m2
	if config.IsUpdateCheckEnabled() {
		t.Error("expected [v] to toggle update notifications off")
	}
}

func TestStateHistory_OpenNavigateRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	_ = config.SaveResumeState(config.ResumeState{
		MediaType: "movie",
		Title:     "The Matrix",
		Target:    "magnet:?xt=urn:btih:matrix",
		TimePos:   300,
		Duration:  7200,
	})

	m := Model{
		state:          StateFrontPage,
		terminalWidth:  100,
		terminalHeight: 30,
	}

	// Open history via [h]
	m1, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	mod := m1.(Model)
	if mod.state != StateHistory {
		t.Fatalf("expected StateHistory on 'h', got %v", mod.state)
	}
	viewOut := mod.View()
	if !strings.Contains(viewOut, "The Matrix") {
		t.Errorf("expected history view to display The Matrix, got:\n%s", viewOut)
	}

	// Remove entry via [d]
	m2, _ := mod.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	mod2 := m2.(Model)
	if len(mod2.historyEntries) != 0 {
		t.Errorf("expected 0 history entries after 'd', got %d", len(mod2.historyEntries))
	}

	// Esc goes back to FrontPage
	m3, _ := mod2.Update(tea.KeyMsg{Type: tea.KeyEsc})
	mod3 := m3.(Model)
	if mod3.state != StateFrontPage {
		t.Errorf("expected StateFrontPage on Esc, got %v", mod3.state)
	}
}

func TestStateSearch_TabTriggersTrending(t *testing.T) {
	m := Model{
		state: StateSearch,
	}
	m1, cmd := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	mod := m1.(Model)
	if mod.state != StateLoading {
		t.Errorf("expected StateLoading after Tab in search, got %v", mod.state)
	}
	if cmd == nil {
		t.Error("expected non-nil trending fetch cmd")
	}
}
