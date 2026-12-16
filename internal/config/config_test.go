package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func isolateConfigEnv(t *testing.T) string {
	t.Helper()
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("PROWLARR_URL", "")
	t.Setenv("PROWLARR_API_KEY", "")

	origAPIKey := ProwlarrAPIKey
	origURL := ProwlarrURL
	origFlare := FlareSolverrURL
	origSeeders := MinimumSeeders
	origCacheMB := DownloadCacheMB
	origSkip := SkipIntroMode
	origAutoResume := AutoResume
	origWayland := WaylandCompat
	origCacheLimit := CacheLimitGB

	ProwlarrAPIKey = ""
	ProwlarrURL = "http://localhost:9696"
	FlareSolverrURL = "http://localhost:8191"
	MinimumSeeders = 5
	DownloadCacheMB = DefaultDownloadCacheMB
	SkipIntroMode = "prompt"
	AutoResume = true
	WaylandCompat = true
	CacheLimitGB = DefaultCacheLimitGB
	watchedMu.Lock()
	WatchedEpisodes = make(map[string]bool)
	watchedMu.Unlock()

	t.Cleanup(func() {
		ProwlarrAPIKey = origAPIKey
		ProwlarrURL = origURL
		FlareSolverrURL = origFlare
		MinimumSeeders = origSeeders
		DownloadCacheMB = origCacheMB
		SkipIntroMode = origSkip
		AutoResume = origAutoResume
		WaylandCompat = origWayland
		CacheLimitGB = origCacheLimit
		watchedMu.Lock()
		WatchedEpisodes = make(map[string]bool)
		watchedMu.Unlock()
	})
	return tmpHome
}

func TestGetGoovieConfigPath_ReturnsValidPath(t *testing.T) {
	isolateConfigEnv(t)
	path := getGoovieConfigPath()
	if path == "" {
		t.Fatal("expected non-empty config path")
	}
	if filepath.Base(path) != "config.json" {
		t.Errorf("expected basename config.json, got %s", filepath.Base(path))
	}
}

func TestGetGoovieConfigPath_CreatesDirectory(t *testing.T) {
	isolateConfigEnv(t)
	path := getGoovieConfigPath()
	dir := filepath.Dir(path)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("expected config dir to exist, got error: %v", err)
	}
	if !info.IsDir() {
		t.Errorf("expected %s to be a directory", dir)
	}
}

func TestSaveAndLoadConfig_RoundTrip(t *testing.T) {
	isolateConfigEnv(t)
	testKey := "test-api-key-12345"
	if err := SaveConfig(testKey); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	if ProwlarrAPIKey != testKey {
		t.Errorf("expected ProwlarrAPIKey=%q, got %q", testKey, ProwlarrAPIKey)
	}

	ProwlarrAPIKey = ""
	if !LoadConfig() {
		t.Fatal("LoadConfig should return true after saving")
	}
	if ProwlarrAPIKey != testKey {
		t.Errorf("expected loaded key=%q, got %q", testKey, ProwlarrAPIKey)
	}
}

func TestSaveConfig_WritesValidJSON(t *testing.T) {
	isolateConfigEnv(t)
	testKey := "my-key"
	if err := SaveConfig(testKey); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	data, err := os.ReadFile(getGoovieConfigPath())
	if err != nil {
		t.Fatalf("failed to read config file: %v", err)
	}

	var cfg AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("config file is not valid JSON: %v", err)
	}
	if cfg.ProwlarrAPIKey != testKey {
		t.Errorf("expected key=%q in file, got %q", testKey, cfg.ProwlarrAPIKey)
	}
}

func TestLoadConfig_NoFile(t *testing.T) {
	isolateConfigEnv(t)
	ProwlarrAPIKey = "original"
	if LoadConfig() {
		t.Error("LoadConfig should return false when no config file exists")
	}
	if ProwlarrAPIKey != "original" {
		t.Errorf("ProwlarrAPIKey should not change on load failure, got %q", ProwlarrAPIKey)
	}
}

func TestLoadConfig_EmptyKeyInFile(t *testing.T) {
	isolateConfigEnv(t)
	_ = os.WriteFile(getGoovieConfigPath(), []byte(`{"prowlarrApiKey": ""}`), 0644)
	if LoadConfig() {
		t.Error("LoadConfig should return false when API key is empty")
	}
}

func TestLoadConfig_MissingAutoResumePreservesTrueDefault(t *testing.T) {
	isolateConfigEnv(t)
	_ = os.WriteFile(getGoovieConfigPath(), []byte(`{"prowlarrApiKey": "abc", "downloadCacheMB": 512}`), 0644)
	if !LoadConfig() {
		t.Fatal("expected LoadConfig to return true")
	}
	if !AutoResume {
		t.Error("AutoResume should remain true when omitted in config.json")
	}
	if !WaylandCompat {
		t.Error("WaylandCompat should remain true when omitted in config.json")
	}
	if DownloadCacheMB != 512 {
		t.Errorf("expected DownloadCacheMB=512, got %d", DownloadCacheMB)
	}
}

func TestLoadConfig_InvalidJSON(t *testing.T) {
	isolateConfigEnv(t)
	_ = os.WriteFile(getGoovieConfigPath(), []byte(`not json at all`), 0644)
	if LoadConfig() {
		t.Error("LoadConfig should return false for invalid JSON")
	}
}

func TestLoadConfig_ValidJSONButMissingKey(t *testing.T) {
	isolateConfigEnv(t)
	_ = os.WriteFile(getGoovieConfigPath(), []byte(`{"someOtherField": "value"}`), 0644)
	if LoadConfig() {
		t.Error("LoadConfig should return false when prowlarrApiKey field is missing")
	}
}

func TestAutoDetectAPIKey_WithFile(t *testing.T) {
	home := isolateConfigEnv(t)
	xmlContent := `<?xml version="1.0" encoding="utf-8"?>
<Config>
  <ApiKey>detected-key-abc123</ApiKey>
</Config>`

	var testPath string
	switch runtime.GOOS {
	case "linux", "darwin":
		testPath = filepath.Join(home, ".config", "Prowlarr", "config.xml")
	default:
		t.Skip("AutoDetect test targets Unix home dir layout")
	}

	_ = os.MkdirAll(filepath.Dir(testPath), 0755)
	_ = os.WriteFile(testPath, []byte(xmlContent), 0644)

	if !AutoDetectAPIKey() {
		t.Error("AutoDetectAPIKey should return true when valid XML exists")
	}
	if ProwlarrAPIKey != "detected-key-abc123" {
		t.Errorf("expected detected key, got %q", ProwlarrAPIKey)
	}
}

func TestAutoDetectAPIKey_WithEmptyApiKey(t *testing.T) {
	home := isolateConfigEnv(t)
	var testPath string
	switch runtime.GOOS {
	case "linux", "darwin":
		testPath = filepath.Join(home, ".config", "Prowlarr", "config.xml")
	default:
		t.Skip("Skipping on non-linux/darwin")
	}

	_ = os.MkdirAll(filepath.Dir(testPath), 0755)
	_ = os.WriteFile(testPath, []byte(`<Config><ApiKey></ApiKey></Config>`), 0644)

	if AutoDetectAPIKey() {
		t.Error("AutoDetectAPIKey should return false when ApiKey is empty")
	}
}

func TestInitConfig_WithEnvVarsStillLoadsSavedSettings(t *testing.T) {
	isolateConfigEnv(t)

	// Persist custom user settings first
	if err := SaveDownloadCacheMB(1024); err != nil {
		t.Fatalf("SaveDownloadCacheMB failed: %v", err)
	}
	if err := SaveSkipIntroMode("auto"); err != nil {
		t.Fatalf("SaveSkipIntroMode failed: %v", err)
	}
	DownloadCacheMB = DefaultDownloadCacheMB
	SkipIntroMode = "prompt"

	t.Setenv("PROWLARR_URL", "http://custom:1234")
	t.Setenv("PROWLARR_API_KEY", "env-key")

	if !InitConfig() {
		t.Error("InitConfig should return true when env vars are set")
	}
	if ProwlarrURL != "http://custom:1234" {
		t.Errorf("expected ProwlarrURL=http://custom:1234, got %s", ProwlarrURL)
	}
	if ProwlarrAPIKey != "env-key" {
		t.Errorf("expected ProwlarrAPIKey=env-key, got %s", ProwlarrAPIKey)
	}
	if DownloadCacheMB != 1024 {
		t.Errorf("expected saved DownloadCacheMB=1024 to still load with env var set, got %d", DownloadCacheMB)
	}
	if SkipIntroMode != "auto" {
		t.Errorf("expected saved SkipIntroMode=auto to still load with env var set, got %s", SkipIntroMode)
	}
}

func TestDefaultVariables(t *testing.T) {
	isolateConfigEnv(t)
	if ProwlarrURL != "http://localhost:9696" {
		t.Errorf("default ProwlarrURL should be http://localhost:9696, got %s", ProwlarrURL)
	}
	if MinimumSeeders != 5 {
		t.Errorf("default MinimumSeeders should be 5, got %d", MinimumSeeders)
	}
	if UserAgent == "" {
		t.Error("UserAgent should not be empty")
	}
	if len(DefaultTrackers) != 3 {
		t.Errorf("expected 3 default trackers, got %d", len(DefaultTrackers))
	}
	if len(QualityOptions) != 4 {
		t.Errorf("expected 4 quality options, got %d", len(QualityOptions))
	}
	if len(AnimeTypeOptions) != 5 {
		t.Errorf("expected 5 anime type options, got %d", len(AnimeTypeOptions))
	}
}

func TestDefaultTrackers_UdpScheme(t *testing.T) {
	for _, tr := range DefaultTrackers {
		if tr[:3] != "udp" {
			t.Errorf("tracker %q should use udp scheme", tr)
		}
	}
}

func TestWriteReadConfig_RoundTrip(t *testing.T) {
	isolateConfigEnv(t)
	autoRes := false
	want := AppConfig{
		ProwlarrAPIKey:  "my-secret-key",
		ProwlarrURL:     "http://custom-prowlarr:9696",
		FlareSolverrURL: "http://custom-flaresolverr:8191",
		MinimumSeeders:  10,
		AutoResume:      &autoRes,
	}

	if err := WriteConfig(want); err != nil {
		t.Fatalf("WriteConfig failed: %v", err)
	}

	got, err := ReadConfig()
	if err != nil {
		t.Fatalf("ReadConfig failed: %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip mismatch: got %+v, want %+v", got, want)
	}
}

func TestSaveConfig_PreservesExistingFields(t *testing.T) {
	isolateConfigEnv(t)
	initial := AppConfig{
		ProwlarrURL:     "http://remote-prowlarr:9696",
		FlareSolverrURL: "http://remote-flaresolverr:8191",
		MinimumSeeders:  8,
	}

	if err := WriteConfig(initial); err != nil {
		t.Fatalf("WriteConfig failed: %v", err)
	}

	if err := SaveConfig("new-api-key"); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	cfg, err := ReadConfig()
	if err != nil {
		t.Fatalf("ReadConfig failed: %v", err)
	}

	if cfg.ProwlarrAPIKey != "new-api-key" {
		t.Errorf("expected api key 'new-api-key', got %q", cfg.ProwlarrAPIKey)
	}
	if cfg.ProwlarrURL != initial.ProwlarrURL {
		t.Errorf("ProwlarrURL was lost: got %q, want %q", cfg.ProwlarrURL, initial.ProwlarrURL)
	}
	if cfg.FlareSolverrURL != initial.FlareSolverrURL {
		t.Errorf("FlareSolverrURL was lost: got %q, want %q", cfg.FlareSolverrURL, initial.FlareSolverrURL)
	}
	if cfg.MinimumSeeders != initial.MinimumSeeders {
		t.Errorf("MinimumSeeders was lost: got %d, want %d", cfg.MinimumSeeders, initial.MinimumSeeders)
	}
}

func TestSaveSettings_PreserveAllGlobalsWithoutExistingFile(t *testing.T) {
	isolateConfigEnv(t)
	ProwlarrAPIKey = "kept-key"
	if err := SaveDownloadCacheMB(512); err != nil {
		t.Fatalf("SaveDownloadCacheMB failed: %v", err)
	}
	if err := SaveSkipIntroMode("auto"); err != nil {
		t.Fatalf("SaveSkipIntroMode failed: %v", err)
	}
	if err := SaveWaylandCompat(false); err != nil {
		t.Fatalf("SaveWaylandCompat failed: %v", err)
	}

	cfg, err := ReadConfig()
	if err != nil {
		t.Fatalf("ReadConfig failed: %v", err)
	}
	if cfg.ProwlarrAPIKey != "kept-key" {
		t.Errorf("expected kept-key, got %q", cfg.ProwlarrAPIKey)
	}
	if cfg.DownloadCacheMB != 512 || cfg.SkipIntroMode != "auto" {
		t.Errorf("settings mismatch: %+v", cfg)
	}
	if cfg.AutoResume == nil || !*cfg.AutoResume {
		t.Errorf("expected AutoResume default true to be preserved, got %v", cfg.AutoResume)
	}
	if cfg.WaylandCompat == nil || *cfg.WaylandCompat {
		t.Errorf("expected WaylandCompat=false, got %v", cfg.WaylandCompat)
	}
}

func TestSaveFlareSolverrURL(t *testing.T) {
	isolateConfigEnv(t)
	if err := SaveFlareSolverrURL("http://127.0.0.1:8191"); err != nil {
		t.Fatalf("SaveFlareSolverrURL failed: %v", err)
	}
	if FlareSolverrURL != "http://127.0.0.1:8191" {
		t.Errorf("global FlareSolverrURL not updated: %q", FlareSolverrURL)
	}
	cfg, err := ReadConfig()
	if err != nil {
		t.Fatalf("ReadConfig failed: %v", err)
	}
	if cfg.FlareSolverrURL != "http://127.0.0.1:8191" {
		t.Errorf("persisted FlareSolverrURL mismatch: %q", cfg.FlareSolverrURL)
	}
}

func TestDownloadCacheMB_DefaultAndSave(t *testing.T) {
	isolateConfigEnv(t)
	if GetDownloadCacheMB() <= 0 {
		t.Errorf("expected positive default cache MB, got %d", GetDownloadCacheMB())
	}
	if err := SaveDownloadCacheMB(512); err != nil {
		t.Fatalf("SaveDownloadCacheMB failed: %v", err)
	}
	if GetDownloadCacheMB() != 512 {
		t.Errorf("expected 512 MB, got %d", GetDownloadCacheMB())
	}
	cfg, err := ReadConfig()
	if err != nil {
		t.Fatalf("ReadConfig failed: %v", err)
	}
	if cfg.DownloadCacheMB != 512 {
		t.Errorf("expected 512 in config, got %d", cfg.DownloadCacheMB)
	}
}

func TestSkipIntroMode_Save(t *testing.T) {
	isolateConfigEnv(t)
	if err := SaveSkipIntroMode("auto"); err != nil {
		t.Fatalf("SaveSkipIntroMode failed: %v", err)
	}
	if SkipIntroMode != "auto" {
		t.Errorf("expected 'auto', got %q", SkipIntroMode)
	}
}

func TestAutoResume_Save(t *testing.T) {
	isolateConfigEnv(t)
	if err := SaveAutoResume(false); err != nil {
		t.Fatalf("SaveAutoResume failed: %v", err)
	}
	if AutoResume {
		t.Errorf("expected false, got %v", AutoResume)
	}
}

func TestWatchedHistory_MarkAndCheck(t *testing.T) {
	isolateConfigEnv(t)
	testKey := "House of the Dragon:S01E01"
	if IsEpisodeWatched(testKey) {
		t.Errorf("expected episode not watched initially")
	}
	if err := MarkEpisodeWatched(testKey); err != nil {
		t.Fatalf("MarkEpisodeWatched failed: %v", err)
	}
	if !IsEpisodeWatched(testKey) {
		t.Errorf("expected episode to be marked watched")
	}
}

func TestResumeState_SaveLoadClear_ClearsStaleLastPos(t *testing.T) {
	isolateConfigEnv(t)
	stateA := ResumeState{
		MediaType: "tv",
		Title:     "Breaking Bad",
		Season:    1,
		Episode:   1,
		Target:    "magnet:?xt=urn:btih:aaaa",
		FileIndex: "0",
	}
	if err := SaveResumeState(stateA); err != nil {
		t.Fatalf("SaveResumeState A failed: %v", err)
	}
	lastPosPath := filepath.Join(GoovieDir(), "last_pos.json")
	_ = os.WriteFile(lastPosPath, []byte(`{"timePos": 999.0, "duration": 2700.0}`), 0644)

	stateB := ResumeState{
		MediaType: "tv",
		Title:     "Breaking Bad",
		Season:    1,
		Episode:   2,
		Target:    "magnet:?xt=urn:btih:aaaa",
		FileIndex: "1",
	}
	if err := SaveResumeState(stateB); err != nil {
		t.Fatalf("SaveResumeState B failed: %v", err)
	}

	loaded, err := LoadResumeState()
	if err != nil {
		t.Fatalf("LoadResumeState failed: %v", err)
	}
	if loaded.TimePos != 0 {
		t.Errorf("expected stale last_pos.json to be cleared on new video, got TimePos=%.2f", loaded.TimePos)
	}

	if err := ClearResumeState(); err != nil {
		t.Fatalf("ClearResumeState failed: %v", err)
	}
	if _, err := LoadResumeState(); err == nil {
		t.Errorf("expected error after clearing resume state")
	}
}

func TestTorrentCache_DirectoryAndPrune(t *testing.T) {
	isolateConfigEnv(t)
	dir := TorrentCacheDir()
	if dir == "" {
		t.Fatal("TorrentCacheDir returned empty")
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("expected torrent cache dir to exist: %v", err)
	}

	// Create an empty folder and an orphaned piece DB
	emptyShow := filepath.Join(dir, "Empty.Show.Folder")
	_ = os.MkdirAll(emptyShow, 0755)
	_ = os.WriteFile(filepath.Join(dir, ".torrent.db"), []byte("stale"), 0644)

	if err := PruneTorrentCache(10, ""); err != nil {
		t.Errorf("PruneTorrentCache failed: %v", err)
	}
	if _, err := os.Stat(emptyShow); !os.IsNotExist(err) {
		t.Errorf("expected empty dir to be pruned")
	}
	if _, err := os.Stat(filepath.Join(dir, ".torrent.db")); !os.IsNotExist(err) {
		t.Errorf("expected orphaned .torrent.db to be cleaned when cache has no media")
	}

	// Verify 0 GB limit clears media files
	mediaDir := filepath.Join(dir, "ShowA")
	_ = os.MkdirAll(mediaDir, 0755)
	f := filepath.Join(mediaDir, "ep1.mkv")
	_ = os.WriteFile(f, []byte("data"), 0644)
	_ = os.Chtimes(f, time.Now(), time.Now())

	if err := PruneTorrentCache(0, ""); err != nil {
		t.Errorf("PruneTorrentCache(0) failed: %v", err)
	}
	if _, err := os.Stat(mediaDir); !os.IsNotExist(err) {
		t.Errorf("expected ShowA to be cleared when maxSizeGB == 0")
	}
}
