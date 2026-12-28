package config

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxHistoryEntries = 15

var historyMu sync.Mutex

// HistoryEntry represents a watched or in-progress media item in the Continue Watching shelf.
type HistoryEntry struct {
	ID           string  `json:"id"`
	MediaType    string  `json:"mediaType"` // "movie", "tv", "anime", "asian"
	Title        string  `json:"title"`
	Season       int     `json:"season,omitempty"`
	Episode      int     `json:"episode,omitempty"`
	EpisodeTitle string  `json:"episodeTitle,omitempty"`
	Target       string  `json:"target"`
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

// HistoryPath returns the path to ~/.goovie/history.json.
func HistoryPath() string {
	dir := GoovieDir()
	_ = os.MkdirAll(dir, 0755)
	return filepath.Join(dir, "history.json")
}

// ComputeHistoryID derives a stable identifier so updates to the same show/movie replace in-place.
func ComputeHistoryID(mediaType, title string, season int, target string) string {
	key := strings.ToLower(strings.TrimSpace(mediaType)) + "|" + strings.ToLower(strings.TrimSpace(title))
	if season > 0 {
		key += fmt.Sprintf("|s%02d", season)
	}
	if strings.TrimSpace(title) == "" {
		key += "|" + target
	}
	sum := sha1.Sum([]byte(key))
	return hex.EncodeToString(sum[:8])
}

// HistoryEntryFromResume converts a ResumeState into a HistoryEntry.
func HistoryEntryFromResume(state ResumeState) HistoryEntry {
	id := ComputeHistoryID(state.MediaType, state.Title, state.Season, state.Target)
	updated := state.UpdatedAt
	if updated == "" {
		updated = time.Now().Format(time.RFC3339)
	}
	return HistoryEntry{
		ID:           id,
		MediaType:    state.MediaType,
		Title:        state.Title,
		Season:       state.Season,
		Episode:      state.Episode,
		EpisodeTitle: state.EpisodeTitle,
		Target:       state.Target,
		FileIndex:    state.FileIndex,
		Referer:      state.Referer,
		SubtitleURL:  state.SubtitleURL,
		ImdbID:       state.ImdbID,
		MalID:        state.MalID,
		AniListID:    state.AniListID,
		TimePos:      state.TimePos,
		Duration:     state.Duration,
		UpdatedAt:    updated,
	}
}

// ToResumeState converts a HistoryEntry back into a ResumeState for playback.
func (h HistoryEntry) ToResumeState() ResumeState {
	return ResumeState{
		MediaType:    h.MediaType,
		Title:        h.Title,
		Season:       h.Season,
		Episode:      h.Episode,
		EpisodeTitle: h.EpisodeTitle,
		Target:       h.Target,
		FileIndex:    h.FileIndex,
		Referer:      h.Referer,
		SubtitleURL:  h.SubtitleURL,
		ImdbID:       h.ImdbID,
		MalID:        h.MalID,
		AniListID:    h.AniListID,
		TimePos:      h.TimePos,
		Duration:     h.Duration,
		UpdatedAt:    h.UpdatedAt,
	}
}

func loadHistoryUnlocked() ([]HistoryEntry, error) {
	data, err := os.ReadFile(HistoryPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var entries []HistoryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func saveHistoryUnlocked(entries []HistoryEntry) error {
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(HistoryPath(), data, 0644)
}

// LoadHistory reads the multi-show Continue Watching history shelf.
func LoadHistory() ([]HistoryEntry, error) {
	historyMu.Lock()
	defer historyMu.Unlock()
	return loadHistoryUnlocked()
}

// UpsertHistory inserts or updates an entry at the top of ~/.goovie/history.json (max 15 entries).
func UpsertHistory(entry HistoryEntry) error {
	if entry.Target == "" {
		return nil
	}
	if entry.ID == "" {
		entry.ID = ComputeHistoryID(entry.MediaType, entry.Title, entry.Season, entry.Target)
	}
	if entry.UpdatedAt == "" {
		entry.UpdatedAt = time.Now().Format(time.RFC3339)
	}

	historyMu.Lock()
	defer historyMu.Unlock()

	existing, _ := loadHistoryUnlocked()
	filtered := make([]HistoryEntry, 0, len(existing)+1)
	filtered = append(filtered, entry)
	for _, item := range existing {
		if item.ID == entry.ID {
			continue
		}
		filtered = append(filtered, item)
		if len(filtered) >= maxHistoryEntries {
			break
		}
	}
	return saveHistoryUnlocked(filtered)
}

// RemoveHistoryEntry deletes an entry by ID from ~/.goovie/history.json.
func RemoveHistoryEntry(id string) error {
	if id == "" {
		return nil
	}
	historyMu.Lock()
	defer historyMu.Unlock()

	existing, err := loadHistoryUnlocked()
	if err != nil {
		return err
	}
	out := make([]HistoryEntry, 0, len(existing))
	for _, item := range existing {
		if item.ID != id {
			out = append(out, item)
		}
	}
	return saveHistoryUnlocked(out)
}
