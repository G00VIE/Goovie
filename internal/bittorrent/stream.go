package bittorrent

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"bubble-stream/internal/config"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/types"
)

// StreamSession represents an active local streaming session.
type StreamSession struct {
	StreamURL     string
	Torrent       *torrent.Torrent
	File          *torrent.File
	server        *http.Server
	listener      net.Listener
	engineDataDir string
	lastOffset    atomic.Int64
	stopPrefetch  chan struct{}
	prefetchOnce  sync.Once
	closed        bool
	mu            sync.Mutex
}

// Close shuts down the local HTTP streaming server, stops background prefetching,
// closes ports, and drops the torrent from the engine while preserving downloaded chunks in persistent cache.
func (s *StreamSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true

	s.prefetchOnce.Do(func() {
		if s.stopPrefetch != nil {
			close(s.stopPrefetch)
		}
	})

	if s.server != nil {
		s.server.SetKeepAlivesEnabled(false)
		_ = s.server.Close()
		s.server = nil
	}
	if s.listener != nil {
		_ = s.listener.Close()
		s.listener = nil
	}
	if s.Torrent != nil {
		s.Torrent.Drop()
		s.Torrent = nil
	}
}

type trackingReadSeeker struct {
	reader     torrent.Reader
	fileLen    int64
	pos        int64
	isTailProbe bool
	onAdvance  func(int64)
}

func (tr *trackingReadSeeker) Read(p []byte) (int, error) {
	n, err := tr.reader.Read(p)
	if n > 0 {
		tr.pos += int64(n)
		if !tr.isTailProbe && tr.onAdvance != nil {
			tr.onAdvance(tr.pos)
		}
	}
	return n, err
}

func (tr *trackingReadSeeker) Seek(offset int64, whence int) (int64, error) {
	newPos, err := tr.reader.Seek(offset, whence)
	if err == nil {
		tr.pos = newPos
		// Detect FFmpeg/mpv container tail probes (near EOF) or SeekEnd size queries
		if whence == io.SeekEnd || newPos >= tr.fileLen {
			tr.isTailProbe = true
		} else if tr.fileLen > 32*1024*1024 && newPos > tr.fileLen-16*1024*1024 {
			tr.isTailProbe = true
			tr.reader.SetReadahead(4 * 1024 * 1024)
		} else {
			tr.isTailProbe = false
			if tr.onAdvance != nil {
				tr.onAdvance(newPos)
			}
		}
	}
	return newPos, err
}

// prioritizeSequentialWindow sets sequential piece priorities ahead of playheadOffset
// so BitTorrent continues filling the cache buffer even if mpv pauses or stops pulling HTTP bytes.
func prioritizeSequentialWindow(t *torrent.Torrent, f *torrent.File, playheadOffset int64, cacheBytes int64) {
	if t == nil || f == nil {
		return
	}
	info := t.Info()
	if info == nil || info.PieceLength <= 0 {
		return
	}

	pieceLen := info.PieceLength
	beginIdx := f.BeginPieceIndex()
	endIdx := f.EndPieceIndex()
	if endIdx <= beginIdx {
		return
	}

	if playheadOffset < 0 {
		playheadOffset = 0
	}
	if playheadOffset > f.Length() {
		playheadOffset = f.Length()
	}

	absOffset := f.Offset() + playheadOffset
	curPiece := int(absOffset / pieceLen)
	if curPiece < beginIdx {
		curPiece = beginIdx
	}

	windowPieces := int((cacheBytes + pieceLen - 1) / pieceLen)
	if windowPieces < 4 {
		windowPieces = 4
	}

	highEnd := curPiece + 3
	if highEnd > endIdx {
		highEnd = endIdx
	}
	readaheadEnd := curPiece + windowPieces
	if readaheadEnd > endIdx {
		readaheadEnd = endIdx
	}

	for i := beginIdx; i < endIdx; i++ {
		var prio types.PiecePriority
		switch {
		case i >= curPiece && i < highEnd:
			prio = types.PiecePriorityHigh
		case i >= highEnd && i < readaheadEnd:
			prio = types.PiecePriorityReadahead
		default:
			prio = types.PiecePriorityNormal
		}
		t.Piece(i).SetPriority(prio)
	}
}

func (s *StreamSession) runSequentialPrefetcher(cacheBytes int64) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopPrefetch:
			return
		case <-ticker.C:
			s.mu.Lock()
			t := s.Torrent
			f := s.File
			closed := s.closed
			s.mu.Unlock()
			if closed || t == nil || f == nil {
				return
			}
			prioritizeSequentialWindow(t, f, s.lastOffset.Load(), cacheBytes)
		}
	}
}

// StartStreamServer creates a local HTTP server streaming the requested file from the torrent.
// Accepts either a magnet URI or a local .torrent file path.
// If fileIndex < 0, it automatically selects the largest video file in the torrent.
func (e *Engine) StartStreamServer(ctx context.Context, source string, fileIndex int) (*StreamSession, error) {
	cl := e.Client()
	if cl == nil {
		return nil, fmt.Errorf("engine is closed")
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

	select {
	case <-t.GotInfo():
	case <-ctx.Done():
		t.Drop()
		return nil, fmt.Errorf("timed out waiting for torrent metadata: %w", ctx.Err())
	}

	files := t.Files()
	if len(files) == 0 {
		t.Drop()
		return nil, fmt.Errorf("no files found in torrent")
	}

	var targetFile *torrent.File
	if fileIndex >= 0 && fileIndex < len(files) {
		targetFile = files[fileIndex]
	} else {
		// Pick largest file (typical for movie releases)
		var maxLen int64 = -1
		for _, f := range files {
			if f.Length() > maxLen {
				maxLen = f.Length()
				targetFile = f
			}
		}
	}

	if targetFile == nil {
		t.Drop()
		return nil, fmt.Errorf("target file not found")
	}

	cacheBytes := int64(config.GetDownloadCacheMB()) * 1024 * 1024
	targetFile.Download()
	prioritizeSequentialWindow(t, targetFile, 0, cacheBytes)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Drop()
		return nil, fmt.Errorf("failed to bind local stream port: %w", err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	streamURL := fmt.Sprintf("http://127.0.0.1:%d/stream", port)

	session := &StreamSession{
		StreamURL:     streamURL,
		Torrent:       t,
		File:          targetFile,
		listener:      listener,
		engineDataDir: e.DataDir(),
		stopPrefetch:  make(chan struct{}),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		reader := targetFile.NewReader()
		readahead := int64(config.GetDownloadCacheMB()) * 1024 * 1024
		reader.SetReadahead(readahead)
		reader.SetResponsive()
		defer reader.Close()

		tracked := &trackingReadSeeker{
			reader:  reader,
			fileLen: targetFile.Length(),
			onAdvance: func(pos int64) {
				// Advance tracked cursor monotonically unless user sought backwards
				if pos > 0 {
					session.lastOffset.Store(pos)
				}
			},
		}

		// Ensure io.ReadSeeker interface is satisfied cleanly
		var rs io.ReadSeeker = tracked
		w.Header().Set("Content-Type", "video/octet-stream")
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, targetFile.DisplayPath(), time.Time{}, rs)
	})

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	session.server = server

	go session.runSequentialPrefetcher(cacheBytes)
	go func() {
		_ = server.Serve(listener)
	}()

	return session, nil
}
