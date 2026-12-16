package config

import (
	"fmt"
	"testing"
)

func TestHistory_UpsertLoadRemoveAndCap(t *testing.T) {
	isolateConfigEnv(t)

	for i := 1; i <= 18; i++ {
		err := UpsertHistory(HistoryEntry{
			MediaType: "movie",
			Title:     fmt.Sprintf("Movie %02d", i),
			Target:    fmt.Sprintf("magnet:?xt=urn:btih:%040d", i),
			TimePos:   float64(i * 60),
			Duration:  3600,
		})
		if err != nil {
			t.Fatalf("UpsertHistory %d failed: %v", i, err)
		}
	}

	entries, err := LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory failed: %v", err)
	}
	if len(entries) != maxHistoryEntries {
		t.Fatalf("expected history capped at %d entries, got %d", maxHistoryEntries, len(entries))
	}
	if entries[0].Title != "Movie 18" {
		t.Errorf("expected most recent entry 'Movie 18' first, got %q", entries[0].Title)
	}

	// Updating an older show should move it to index 0 without duplicating
	err = UpsertHistory(HistoryEntry{
		MediaType: "movie",
		Title:     "Movie 10",
		Target:    fmt.Sprintf("magnet:?xt=urn:btih:%040d", 10),
		TimePos:   1200,
		Duration:  3600,
	})
	if err != nil {
		t.Fatalf("UpsertHistory update failed: %v", err)
	}
	entries, _ = LoadHistory()
	if entries[0].Title != "Movie 10" || entries[0].TimePos != 1200 {
		t.Errorf("expected updated Movie 10 at top, got %+v", entries[0])
	}
	if len(entries) != maxHistoryEntries {
		t.Errorf("expected count to stay %d after upsert, got %d", maxHistoryEntries, len(entries))
	}

	// Remove top entry
	if err := RemoveHistoryEntry(entries[0].ID); err != nil {
		t.Fatalf("RemoveHistoryEntry failed: %v", err)
	}
	afterRemove, _ := LoadHistory()
	if len(afterRemove) != maxHistoryEntries-1 {
		t.Errorf("expected %d entries after remove, got %d", maxHistoryEntries-1, len(afterRemove))
	}
}

func TestSaveResumeState_UpdatesHistory(t *testing.T) {
	isolateConfigEnv(t)

	err := SaveResumeState(ResumeState{
		MediaType: "tv",
		Title:     "Breaking Bad",
		Season:    1,
		Episode:   3,
		Target:    "magnet:?xt=urn:btih:mock",
		ImdbID:    "tt0903747",
		TimePos:   420,
		Duration:  2800,
	})
	if err != nil {
		t.Fatalf("SaveResumeState failed: %v", err)
	}

	hist, err := LoadHistory()
	if err != nil {
		t.Fatalf("LoadHistory failed: %v", err)
	}
	if len(hist) != 1 || hist[0].Title != "Breaking Bad" || hist[0].ImdbID != "tt0903747" {
		t.Errorf("unexpected history after SaveResumeState: %+v", hist)
	}
}
