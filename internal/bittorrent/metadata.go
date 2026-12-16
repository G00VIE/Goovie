package bittorrent

import (
	"context"
	"fmt"
	"os"
	"time"

	"bubble-stream/internal/sysutil"
)

// FileItem represents a file inside a multi-file or single-file torrent.
type FileItem struct {
	Index  int
	Path   string
	Length int64
}

// FormatLine formats the file item to match the format expected by Goovie's episode parser:
// e.g. "0  Friends.S04E01.mkv (245.3 MB)"
func (f FileItem) FormatLine() string {
	return fmt.Sprintf("%d  %s (%s)", f.Index, f.Path, FormatBytes(f.Length))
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

// FetchFiles downloads torrent metadata in an isolated ephemeral engine and returns all files within the torrent.
// This never modifies or deletes files inside the persistent torrent_cache directory.
func (e *Engine) FetchFiles(source string, timeout time.Duration) ([]FileItem, error) {
	if e.Client() == nil {
		return nil, fmt.Errorf("engine is closed")
	}

	tmpDir, err := os.MkdirTemp("", "goovie_meta_*")
	if err != nil {
		return nil, fmt.Errorf("failed to create metadata temp dir: %w", err)
	}
	sysutil.RegisterTempDir(tmpDir)

	metaEngine, err := NewEphemeralEngine(tmpDir)
	if err != nil {
		sysutil.RemoveTempDir(tmpDir)
		return nil, err
	}
	defer func() {
		metaEngine.Close()
		sysutil.RemoveTempDir(tmpDir)
	}()

	cl := metaEngine.Client()
	if cl == nil {
		return nil, fmt.Errorf("metadata engine is closed")
	}

	t, err := addTorrentSource(cl, source)
	if err != nil {
		return nil, err
	}

	var trackerTiers [][]string
	for _, tr := range AllTrackers() {
		trackerTiers = append(trackerTiers, []string{tr})
	}
	t.AddTrackers(trackerTiers)

	defer t.Drop()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	select {
	case <-t.GotInfo():
	case <-ctx.Done():
		return nil, fmt.Errorf("timed out waiting for torrent metadata: %w", ctx.Err())
	}

	files := t.Files()
	items := make([]FileItem, 0, len(files))
	for i, f := range files {
		items = append(items, FileItem{
			Index:  i,
			Path:   f.DisplayPath(),
			Length: f.Length(),
		})
	}
	return items, nil
}
