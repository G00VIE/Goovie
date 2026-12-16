package config

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ProwlarrAPIKey  = ""
	ProwlarrURL     = "http://localhost:9696"
	FlareSolverrURL = "http://localhost:8191"
	MinimumSeeders  = 5
	AnikotoBaseURL  = "https://anikototv.bz"
	UserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

	DefaultTrackers = []string{
		"udp://tracker.opentrackr.org:1337/announce",
		"udp://open.stealth.si:80/announce",
		"udp://tracker.torrent.eu.org:451/announce",
	}

	QualityOptions       = []string{"All", "720p", "1080p", "4K"}
	AnimeTypeOptions     = []string{"All", "Series", "Movies", "OVA", "Special"}
	DownloadCacheOptions = []int{150, 256, 512, 1024}
	SkipIntroOptions     = []string{"prompt", "auto", "off"}
	CacheLimitOptions    = []int{2, 5, 10, 0} // 0 = Clear on exit

	DefaultDownloadCacheMB = 256
	DefaultCacheLimitGB    = 10
	DownloadCacheMB        = DefaultDownloadCacheMB
	SkipIntroMode          = "prompt"
	AutoResume             = true
	WaylandCompat          = true
	CheckUpdates           = true
	CacheLimitGB           = DefaultCacheLimitGB
	WatchedEpisodes        = make(map[string]bool)

	configMu  sync.Mutex
	watchedMu sync.RWMutex
)

type AppConfig struct {
	ProwlarrAPIKey  string `json:"prowlarrApiKey"`
	ProwlarrURL     string `json:"prowlarrUrl,omitempty"`
	FlareSolverrURL string `json:"flaresolverrUrl,omitempty"`
	MinimumSeeders  int    `json:"minimumSeeders,omitempty"`
	DownloadCacheMB int    `json:"downloadCacheMB,omitempty"`
	SkipIntroMode   string `json:"skipIntroMode,omitempty"`
	AutoResume      *bool  `json:"autoResume,omitempty"`
	WaylandCompat   *bool  `json:"waylandCompat,omitempty"`
	CheckUpdates    *bool  `json:"checkUpdates,omitempty"`
	CacheLimitGB    *int   `json:"cacheLimitGB,omitempty"`
}

type prowlarrXMLConfig struct {
	XMLName xml.Name `xml:"Config"`
	ApiKey  string   `xml:"ApiKey"`
}

// GoovieDir returns the per-user data directory used by goovie.
// Never falls back to the current working directory to avoid polluting workspaces.
func GoovieDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(os.TempDir(), "goovie_data")
	}
	return filepath.Join(home, ".goovie")
}

// TorrentCacheDir returns the persistent directory where torrent chunks and files are stored.
func TorrentCacheDir() string {
	dir := filepath.Join(GoovieDir(), "torrent_cache")
	_ = os.MkdirAll(dir, 0755)
	return dir
}

func AppConfigPath() string {
	dir := GoovieDir()
	_ = os.MkdirAll(dir, 0755)
	return filepath.Join(dir, "config.json")
}

func getGoovieConfigPath() string {
	return AppConfigPath()
}

// writeFileAtomic safely writes data to path via temp file + sync + rename with retries.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp.*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpName, perm)

	var renameErr error
	for i := 0; i < 4; i++ {
		renameErr = os.Rename(tmpName, path)
		if renameErr == nil {
			cleanupTmp = false
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return renameErr
}

func readConfigUnlocked() (AppConfig, error) {
	var cfg AppConfig
	data, err := os.ReadFile(AppConfigPath())
	if err != nil {
		return cfg, err
	}
	err = json.Unmarshal(data, &cfg)
	return cfg, err
}

// ReadConfig loads the raw persisted config without touching globals.
func ReadConfig() (AppConfig, error) {
	configMu.Lock()
	defer configMu.Unlock()
	return readConfigUnlocked()
}

func writeConfigUnlocked(cfg AppConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(AppConfigPath(), data, 0644)
}

// WriteConfig saves the full AppConfig formatted with indentation.
func WriteConfig(cfg AppConfig) error {
	configMu.Lock()
	defer configMu.Unlock()
	return writeConfigUnlocked(cfg)
}

func buildMergedConfigUnlocked() AppConfig {
	cfg, err := readConfigUnlocked()
	if err != nil {
		cfg = AppConfig{}
	}
	if cfg.ProwlarrAPIKey == "" && ProwlarrAPIKey != "" {
		cfg.ProwlarrAPIKey = ProwlarrAPIKey
	}
	if cfg.ProwlarrURL == "" && ProwlarrURL != "" {
		cfg.ProwlarrURL = ProwlarrURL
	}
	if cfg.FlareSolverrURL == "" && FlareSolverrURL != "" {
		cfg.FlareSolverrURL = FlareSolverrURL
	}
	if cfg.MinimumSeeders <= 0 && MinimumSeeders > 0 {
		cfg.MinimumSeeders = MinimumSeeders
	}
	if cfg.DownloadCacheMB <= 0 {
		cfg.DownloadCacheMB = GetDownloadCacheMB()
	}
	if cfg.SkipIntroMode == "" && SkipIntroMode != "" {
		cfg.SkipIntroMode = SkipIntroMode
	}
	if cfg.AutoResume == nil {
		v := AutoResume
		cfg.AutoResume = &v
	}
	if cfg.WaylandCompat == nil {
		v := WaylandCompat
		cfg.WaylandCompat = &v
	}
	if cfg.CheckUpdates == nil {
		v := CheckUpdates
		cfg.CheckUpdates = &v
	}
	if cfg.CacheLimitGB == nil {
		v := CacheLimitGB
		cfg.CacheLimitGB = &v
	}
	return cfg
}

func applyConfigToGlobals(cfg AppConfig) {
	if cfg.ProwlarrURL != "" {
		ProwlarrURL = cfg.ProwlarrURL
	}
	if cfg.FlareSolverrURL != "" {
		FlareSolverrURL = cfg.FlareSolverrURL
	}
	if cfg.MinimumSeeders > 0 {
		MinimumSeeders = cfg.MinimumSeeders
	}
	if cfg.DownloadCacheMB > 0 {
		DownloadCacheMB = cfg.DownloadCacheMB
	}
	if cfg.SkipIntroMode != "" {
		SkipIntroMode = cfg.SkipIntroMode
	}
	if cfg.AutoResume != nil {
		AutoResume = *cfg.AutoResume
	} else {
		AutoResume = true
	}
	if cfg.WaylandCompat != nil {
		WaylandCompat = *cfg.WaylandCompat
	} else {
		WaylandCompat = true
	}
	if cfg.CheckUpdates != nil {
		CheckUpdates = *cfg.CheckUpdates
	} else {
		CheckUpdates = true
	}
	if cfg.CacheLimitGB != nil && *cfg.CacheLimitGB >= 0 {
		CacheLimitGB = *cfg.CacheLimitGB
	} else {
		CacheLimitGB = DefaultCacheLimitGB
	}
}

func LoadConfig() bool {
	loadWatchedEpisodes()
	configMu.Lock()
	cfg, err := readConfigUnlocked()
	configMu.Unlock()
	if err != nil {
		return false
	}
	applyConfigToGlobals(cfg)
	if cfg.ProwlarrAPIKey != "" {
		ProwlarrAPIKey = cfg.ProwlarrAPIKey
		return true
	}
	return false
}

// SaveConfig persists a Prowlarr API key while preserving all other configuration fields.
func SaveConfig(key string) error {
	configMu.Lock()
	defer configMu.Unlock()
	cfg := buildMergedConfigUnlocked()
	cfg.ProwlarrAPIKey = key
	ProwlarrAPIKey = key
	return writeConfigUnlocked(cfg)
}

// SaveFlareSolverrURL updates and persists the FlareSolverr URL.
func SaveFlareSolverrURL(u string) error {
	configMu.Lock()
	defer configMu.Unlock()
	cfg := buildMergedConfigUnlocked()
	cfg.FlareSolverrURL = u
	FlareSolverrURL = u
	return writeConfigUnlocked(cfg)
}

// GetDownloadCacheMB returns the configured torrent download cache size in MB (defaults to 256).
func GetDownloadCacheMB() int {
	if DownloadCacheMB <= 0 {
		return DefaultDownloadCacheMB
	}
	return DownloadCacheMB
}

// SaveDownloadCacheMB persists the download cache size in MB.
func SaveDownloadCacheMB(mb int) error {
	configMu.Lock()
	defer configMu.Unlock()
	cfg := buildMergedConfigUnlocked()
	cfg.DownloadCacheMB = mb
	DownloadCacheMB = mb
	return writeConfigUnlocked(cfg)
}

// SaveSkipIntroMode persists the skip intro mode ("prompt", "auto", "off").
func SaveSkipIntroMode(mode string) error {
	configMu.Lock()
	defer configMu.Unlock()
	cfg := buildMergedConfigUnlocked()
	cfg.SkipIntroMode = mode
	SkipIntroMode = mode
	return writeConfigUnlocked(cfg)
}

// SaveAutoResume persists the auto resume toggle.
func SaveAutoResume(enable bool) error {
	configMu.Lock()
	defer configMu.Unlock()
	cfg := buildMergedConfigUnlocked()
	cfg.AutoResume = &enable
	AutoResume = enable
	return writeConfigUnlocked(cfg)
}

// IsWaylandCompatEnabled reports whether Linux Wayland/Hyprland safe mpv flags are enabled.
func IsWaylandCompatEnabled() bool {
	return WaylandCompat
}

// SaveWaylandCompat persists the Linux Wayland/Hyprland mpv compatibility toggle.
func SaveWaylandCompat(enable bool) error {
	configMu.Lock()
	defer configMu.Unlock()
	cfg := buildMergedConfigUnlocked()
	cfg.WaylandCompat = &enable
	WaylandCompat = enable
	return writeConfigUnlocked(cfg)
}

// IsUpdateCheckEnabled reports whether gentle 24h background update notifications are enabled.
func IsUpdateCheckEnabled() bool {
	return CheckUpdates
}

// SaveUpdateCheck persists the background update notification toggle.
func SaveUpdateCheck(enable bool) error {
	configMu.Lock()
	defer configMu.Unlock()
	cfg := buildMergedConfigUnlocked()
	cfg.CheckUpdates = &enable
	CheckUpdates = enable
	return writeConfigUnlocked(cfg)
}

// GetCacheLimitGB returns the configured persistent torrent cache limit in GB (0 = Clear on Exit).
func GetCacheLimitGB() int {
	if CacheLimitGB < 0 {
		return DefaultCacheLimitGB
	}
	return CacheLimitGB
}

// SaveCacheLimitGB persists the persistent torrent cache limit in GB (0 = Clear on Exit).
func SaveCacheLimitGB(gb int) error {
	configMu.Lock()
	defer configMu.Unlock()
	cfg := buildMergedConfigUnlocked()
	cfg.CacheLimitGB = &gb
	CacheLimitGB = gb
	return writeConfigUnlocked(cfg)
}

func WatchedHistoryPath() string {
	dir := GoovieDir()
	_ = os.MkdirAll(dir, 0755)
	return filepath.Join(dir, "watched.json")
}

func loadWatchedEpisodes() {
	watchedMu.Lock()
	defer watchedMu.Unlock()
	loaded := make(map[string]bool)
	data, err := os.ReadFile(WatchedHistoryPath())
	if err == nil {
		_ = json.Unmarshal(data, &loaded)
	}
	WatchedEpisodes = loaded
}

func saveWatchedEpisodesUnlocked() error {
	if WatchedEpisodes == nil {
		WatchedEpisodes = make(map[string]bool)
	}
	data, err := json.MarshalIndent(WatchedEpisodes, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(WatchedHistoryPath(), data, 0644)
}

// IsEpisodeWatched checks if an episode key was marked as watched.
func IsEpisodeWatched(key string) bool {
	watchedMu.RLock()
	if len(WatchedEpisodes) == 0 {
		watchedMu.RUnlock()
		loadWatchedEpisodes()
		watchedMu.RLock()
	}
	res := WatchedEpisodes[key]
	watchedMu.RUnlock()
	return res
}

// MarkEpisodeWatched records that an episode has been watched and persists it.
func MarkEpisodeWatched(key string) error {
	watchedMu.Lock()
	defer watchedMu.Unlock()
	if WatchedEpisodes == nil {
		WatchedEpisodes = make(map[string]bool)
	}
	WatchedEpisodes[key] = true
	return saveWatchedEpisodesUnlocked()
}

func AutoDetectAPIKey() bool {
	var prowlarrConfigPaths []string

	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		progData := os.Getenv("ProgramData")
		if progData == "" {
			progData = `C:\ProgramData`
		}
		prowlarrConfigPaths = append(prowlarrConfigPaths,
			filepath.Join(progData, "Prowlarr", "config.xml"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Prowlarr", "config.xml"),
			filepath.Join(os.Getenv("APPDATA"), "Prowlarr", "config.xml"),
		)
		if home != "" {
			prowlarrConfigPaths = append(prowlarrConfigPaths,
				filepath.Join(home, "AppData", "Local", "Prowlarr", "config.xml"),
				filepath.Join(home, "AppData", "Roaming", "Prowlarr", "config.xml"),
			)
		}
	} else if runtime.GOOS == "darwin" {
		if home != "" {
			prowlarrConfigPaths = append(prowlarrConfigPaths, filepath.Join(home, ".config", "Prowlarr", "config.xml"))
			prowlarrConfigPaths = append(prowlarrConfigPaths, filepath.Join(home, "Library", "Application Support", "Prowlarr", "config.xml"))
		}
	} else { // linux
		if home != "" {
			prowlarrConfigPaths = append(prowlarrConfigPaths, filepath.Join(home, ".config", "Prowlarr", "config.xml"))
		}
		prowlarrConfigPaths = append(prowlarrConfigPaths, "/var/lib/prowlarr/config.xml")
	}

	for _, p := range prowlarrConfigPaths {
		data, err := os.ReadFile(p)
		if err == nil {
			trimmed := bytes.TrimSpace(data)
			if len(trimmed) == 0 || bytes.ContainsRune(trimmed, 0) {
				continue
			}
			var xmlCfg prowlarrXMLConfig
			if err := xml.Unmarshal(trimmed, &xmlCfg); err == nil && strings.TrimSpace(xmlCfg.ApiKey) != "" {
				ProwlarrAPIKey = strings.TrimSpace(xmlCfg.ApiKey)
				return true
			}
		}
	}
	return false
}

func InitConfig() bool {
	loaded := LoadConfig()

	if envURL := os.Getenv("PROWLARR_URL"); envURL != "" {
		ProwlarrURL = envURL
	}
	if envKey := os.Getenv("PROWLARR_API_KEY"); envKey != "" {
		ProwlarrAPIKey = envKey
		return true
	}

	if loaded {
		return true
	}
	if AutoDetectAPIKey() {
		_ = SaveConfig(ProwlarrAPIKey)
		return true
	}
	return false
}

// ResumeState represents the last watched stream session for 1-click continuation.
type ResumeState struct {
	MediaType    string  `json:"mediaType"` // "movie", "tv", "anime", "asian"
	Title        string  `json:"title"`
	Season       int     `json:"season,omitempty"`
	Episode      int     `json:"episode,omitempty"`
	EpisodeTitle string  `json:"episodeTitle,omitempty"`
	Target       string  `json:"target"` // Magnet, .torrent path, or Stream URL
	FileIndex    string  `json:"fileIndex,omitempty"`
	Referer      string  `json:"referer,omitempty"`
	SubtitleURL  string  `json:"subtitleURL,omitempty"`
	ImdbID       string  `json:"imdbId,omitempty"`
	MalID        int     `json:"malId,omitempty"`
	AniListID    int     `json:"aniListId,omitempty"`
	TimePos      float64 `json:"timePos,omitempty"`
	Duration     float64 `json:"duration,omitempty"`
	UpdatedAt    string  `json:"updatedAt"`
}

func ResumeStatePath() string {
	return filepath.Join(GoovieDir(), "resume.json")
}

// LoadResumeState reads the persistent resume state, syncing any recent timestamp from last_pos.json.
func LoadResumeState() (*ResumeState, error) {
	data, err := os.ReadFile(ResumeStatePath())
	if err != nil {
		return nil, err
	}
	var state ResumeState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	lastPosPath := filepath.Join(GoovieDir(), "last_pos.json")
	if posData, err := os.ReadFile(lastPosPath); err == nil {
		var pos struct {
			TimePos  float64 `json:"timePos"`
			Duration float64 `json:"duration"`
		}
		if json.Unmarshal(posData, &pos) == nil && pos.TimePos > 0 {
			state.TimePos = pos.TimePos
			if pos.Duration > 0 {
				state.Duration = pos.Duration
			}
		}
	}
	return &state, nil
}

// SaveResumeState persists the current stream state for 1-click continuation.
// Clears stale last_pos.json when switching to a different video target/fileIndex.
func SaveResumeState(state ResumeState) error {
	if existingData, err := os.ReadFile(ResumeStatePath()); err == nil {
		var prev ResumeState
		if json.Unmarshal(existingData, &prev) == nil {
			if prev.Target != state.Target || prev.FileIndex != state.FileIndex {
				_ = os.Remove(filepath.Join(GoovieDir(), "last_pos.json"))
			}
		}
	} else if state.TimePos <= 0 {
		_ = os.Remove(filepath.Join(GoovieDir(), "last_pos.json"))
	}

	if state.UpdatedAt == "" {
		state.UpdatedAt = time.Now().Format(time.RFC3339)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(ResumeStatePath(), data, 0644); err != nil {
		return err
	}
	_ = UpsertHistory(HistoryEntryFromResume(state))
	return nil
}

// ClearResumeState removes the saved resume state.
func ClearResumeState() error {
	_ = os.Remove(filepath.Join(GoovieDir(), "last_pos.json"))
	err := os.Remove(ResumeStatePath())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// GetTorrentCacheSize calculates the total bytes used by persistent torrent cache.
func GetTorrentCacheSize() (int64, error) {
	var totalSize int64
	dir := TorrentCacheDir()
	err := filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			totalSize += info.Size()
		}
		return nil
	})
	return totalSize, err
}

// ClearTorrentCache purges all files in the torrent cache directory (including piece completion DBs).
// Callers must close any open torrent engine first so SQLite file handles are released on Windows/Linux.
func ClearTorrentCache() error {
	dir := TorrentCacheDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var firstErr error
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func cleanupOrphanedPieceDBs(dir string) {
	for _, dbName := range []string{".torrent.db", ".torrent.db-wal", ".torrent.db-shm", ".torrent.bolt.db"} {
		_ = os.Remove(filepath.Join(dir, dbName))
	}
}

// PruneTorrentCache removes older torrent files if the cache size exceeds maxSizeGB, preserving active items.
// Uses recursive newest-file ModTime for accurate LRU ordering and removes empty directories and orphaned DBs.
func PruneTorrentCache(maxSizeGB int, keepActiveName string) error {
	if maxSizeGB < 0 {
		maxSizeGB = DefaultCacheLimitGB
	}
	maxBytes := int64(maxSizeGB) * 1024 * 1024 * 1024
	dir := TorrentCacheDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	type itemInfo struct {
		path    string
		size    int64
		modTime time.Time
	}
	var items []itemInfo
	var totalSize int64

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		fullPath := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}
		var itemSize int64
		var fileCount int
		newestMod := info.ModTime()
		_ = filepath.Walk(fullPath, func(_ string, f os.FileInfo, walkErr error) error {
			if walkErr == nil && f != nil {
				if !f.IsDir() {
					fileCount++
					itemSize += f.Size()
					if f.ModTime().After(newestMod) {
						newestMod = f.ModTime()
					}
				}
			}
			return nil
		})
		if fileCount == 0 && info.IsDir() {
			if keepActiveName == "" || !strings.Contains(fullPath, keepActiveName) {
				_ = os.RemoveAll(fullPath)
			}
			continue
		}
		totalSize += itemSize
		items = append(items, itemInfo{
			path:    fullPath,
			size:    itemSize,
			modTime: newestMod,
		})
	}

	if len(items) == 0 {
		cleanupOrphanedPieceDBs(dir)
		return nil
	}

	if totalSize <= maxBytes {
		return nil
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].modTime.Before(items[j].modTime)
	})

	remaining := len(items)
	for _, item := range items {
		if keepActiveName != "" && strings.Contains(item.path, keepActiveName) {
			continue
		}
		if err := os.RemoveAll(item.path); err == nil {
			totalSize -= item.size
			remaining--
		}
		if maxSizeGB > 0 && totalSize <= maxBytes {
			break
		}
	}

	if remaining == 0 {
		cleanupOrphanedPieceDBs(dir)
	}
	return nil
}

// FormatBytes formats byte count into human-readable size (e.g. 245.3 MB, 1.2 GB).
func FormatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
