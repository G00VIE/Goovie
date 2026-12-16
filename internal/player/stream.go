package player

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bubble-stream/internal/assets"
	"bubble-stream/internal/bittorrent"
	"bubble-stream/internal/config"
	"bubble-stream/internal/sysutil"
	tea "github.com/charmbracelet/bubbletea"
)

var proxySeq uint64
var GlobalJar, _ = cookiejar.New(nil)
var GlobalProxy *VibeProxy

var pngIENDMarker = []byte{0x49, 0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82}

const maxProxySessions = 32

type VibeSegment struct{ URL string }
type VibeSession struct {
	MasterURL   string
	Referer     string
	Variants    map[string][]VibeSegment
	VariantURLs map[string]string
	Keys        map[string]string
	Mu          sync.Mutex
}
type VibeProxy struct {
	BaseURL      string
	Sessions     map[string]*VibeSession
	SessionOrder []string
	Mu           sync.Mutex
	server       *http.Server
	listener     net.Listener
	httpClient   *http.Client
}

type PlayerFinishedMsg struct {
	Err error
}

var (
	activeProcMu      sync.Mutex
	activePlayerCmd   *exec.Cmd
	activeStreamSess  *bittorrent.StreamSession
	activePlayerCancel context.CancelFunc
)

// KillActivePlayer terminates any currently running MPV instance and closes its stream session.
func KillActivePlayer() {
	activeProcMu.Lock()
	cancel := activePlayerCancel
	cmd := activePlayerCmd
	sess := activeStreamSess
	activeProcMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if sess != nil {
		sess.Close()
	}
}

func (p *VibeProxy) client() *http.Client {
	if p.httpClient != nil {
		return p.httpClient
	}
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     60 * time.Second,
		},
	}
}

func InitProxy() {
	GlobalProxy = &VibeProxy{
		Sessions: make(map[string]*VibeSession),
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 16,
				IdleConnTimeout:     60 * time.Second,
			},
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/stream/", GlobalProxy.handle)
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		GlobalProxy.server = server
		GlobalProxy.listener = listener
		GlobalProxy.BaseURL = "http://" + listener.Addr().String()
		go server.Serve(listener)
	}
}

// CloseProxy terminates the anime proxy server and closes all listening ports.
func CloseProxy() {
	if GlobalProxy != nil {
		GlobalProxy.Mu.Lock()
		defer GlobalProxy.Mu.Unlock()
		if GlobalProxy.server != nil {
			GlobalProxy.server.SetKeepAlivesEnabled(false)
			_ = GlobalProxy.server.Close()
			GlobalProxy.server = nil
		}
		if GlobalProxy.listener != nil {
			_ = GlobalProxy.listener.Close()
			GlobalProxy.listener = nil
		}
	}
}

func fetchHTTPWithReferer(client *http.Client, reqURL string, referer string) ([]byte, error) {
	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", config.UserAgent)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP error: %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func fetchHTTPWithRefererRetry(client *http.Client, reqURL string, referer string, attempts int) ([]byte, error) {
	var lastErr error
	for i := 0; i < attempts; i++ {
		target := refreshCdnToken(reqURL)
		data, err := fetchHTTPWithReferer(client, target, referer)
		if err == nil {
			return data, nil
		}
		lastErr = err
		if i < attempts-1 {
			time.Sleep(time.Duration(i+1) * 250 * time.Millisecond)
		}
	}
	return nil, lastErr
}

func (p *VibeProxy) Register(masterURL, referer string) string {
	seq := atomic.AddUint64(&proxySeq, 1)
	id := fmt.Sprintf("%s-%x", strconv.FormatInt(time.Now().UnixNano(), 36), seq)
	p.Mu.Lock()
	if p.Sessions == nil {
		p.Sessions = make(map[string]*VibeSession)
	}
	p.Sessions[id] = &VibeSession{
		MasterURL:   masterURL,
		Referer:     referer,
		Variants:    make(map[string][]VibeSegment),
		VariantURLs: make(map[string]string),
		Keys:        make(map[string]string),
	}
	p.SessionOrder = append(p.SessionOrder, id)
	for len(p.SessionOrder) > maxProxySessions {
		evictID := p.SessionOrder[0]
		p.SessionOrder = p.SessionOrder[1:]
		delete(p.Sessions, evictID)
	}
	p.Mu.Unlock()
	return p.BaseURL + "/stream/" + id + "/master.m3u8"
}

func (p *VibeProxy) handle(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/stream/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	sessionID := parts[0]

	p.Mu.Lock()
	session, ok := p.Sessions[sessionID]
	p.Mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}

	switch {
	case len(parts) == 2 && parts[1] == "master.m3u8":
		p.serveMaster(w, sessionID, session)
	case len(parts) == 2 && strings.HasSuffix(parts[1], ".m3u8"):
		p.serveVariant(w, sessionID, session, parts[1])
	case len(parts) == 4 && parts[2] == "seg":
		p.serveSegment(w, r, session, parts[1], parts[3])
	case len(parts) == 4 && parts[2] == "key":
		p.serveKey(w, r, session, parts[1], parts[3])
	default:
		http.NotFound(w, r)
	}
}

func resolvePlaylistURL(baseURL, entry string) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return entry
	}
	if entry == "" {
		if idx := strings.LastIndex(base.Path, "/"); idx >= 0 {
			base.Path = base.Path[:idx+1]
		}
		base.RawQuery = ""
		base.Fragment = ""
		return base.String()
	}
	ref, err := url.Parse(entry)
	if err != nil {
		return entry
	}
	return base.ResolveReference(ref).String()
}

func rewritePlaylistLines(playlist string, mapLine func(string) string) string {
	lines := strings.Split(strings.ReplaceAll(playlist, "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = mapLine(line)
	}
	return strings.Join(lines, "\n")
}

func stripPNGWrapper(data []byte) []byte {
	idx := bytes.Index(data, pngIENDMarker)
	if idx < 0 {
		return data
	}
	return data[idx+len(pngIENDMarker):]
}

func writePlaylist(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	_, _ = io.WriteString(w, body)
}

func (p *VibeProxy) serveMaster(w http.ResponseWriter, sessionID string, session *VibeSession) {
	bodyBytes, err := fetchHTTPWithRefererRetry(p.client(), session.MasterURL, session.Referer, 2)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	body := string(bodyBytes)

	if strings.Contains(body, "#EXTINF:") || strings.Contains(body, "#EXT-X-TARGETDURATION:") {
		p.serveVariantContent(w, sessionID, session, "main", session.MasterURL, body)
		return
	}

	session.Mu.Lock()
	defer session.Mu.Unlock()

	varIdx := 0
	uriRE := regexp.MustCompile(`URI="([^"]+)"`)

	rewritten := rewritePlaylistLines(body, func(line string) string {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			return line
		}
		if strings.HasPrefix(trimmed, "#") {
			if uriRE.MatchString(trimmed) {
				return uriRE.ReplaceAllStringFunc(trimmed, func(match string) string {
					sub := uriRE.FindStringSubmatch(match)
					if len(sub) < 2 {
						return match
					}
					resolved := resolvePlaylistURL(session.MasterURL, sub[1])
					vKey := fmt.Sprintf("v%d", varIdx)
					varIdx++
					session.VariantURLs[vKey] = resolved
					return fmt.Sprintf(`URI="%s/stream/%s/%s.m3u8"`, p.BaseURL, sessionID, vKey)
				})
			}
			return line
		}

		resolved := resolvePlaylistURL(session.MasterURL, trimmed)
		vKey := fmt.Sprintf("v%d", varIdx)
		varIdx++
		session.VariantURLs[vKey] = resolved
		return fmt.Sprintf("%s/stream/%s/%s.m3u8", p.BaseURL, sessionID, vKey)
	})
	writePlaylist(w, rewritten)
}

func (p *VibeProxy) serveVariant(w http.ResponseWriter, sessionID string, session *VibeSession, variantName string) {
	variantKey := strings.TrimSuffix(variantName, ".m3u8")

	session.Mu.Lock()
	variantURL, ok := session.VariantURLs[variantKey]
	session.Mu.Unlock()

	if !ok {
		variantURL = resolvePlaylistURL(session.MasterURL, variantName)
	}

	bodyBytes, err := fetchHTTPWithRefererRetry(p.client(), variantURL, session.Referer, 2)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	body := string(bodyBytes)
	p.serveVariantContent(w, sessionID, session, variantKey, variantURL, body)
}

func (p *VibeProxy) serveVariantContent(w http.ResponseWriter, sessionID string, session *VibeSession, variantKey, variantURL, body string) {
	session.Mu.Lock()
	defer session.Mu.Unlock()

	var segments []VibeSegment
	keyIdx := 0
	uriRE := regexp.MustCompile(`URI="([^"]+)"`)

	rewritten := rewritePlaylistLines(body, func(line string) string {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			return line
		}
		if strings.HasPrefix(trimmed, "#") {
			if (strings.HasPrefix(trimmed, "#EXT-X-KEY") || strings.HasPrefix(trimmed, "#EXT-X-MAP")) && uriRE.MatchString(trimmed) {
				return uriRE.ReplaceAllStringFunc(trimmed, func(match string) string {
					sub := uriRE.FindStringSubmatch(match)
					if len(sub) < 2 {
						return match
					}
					resolved := resolvePlaylistURL(variantURL, sub[1])
					kID := fmt.Sprintf("%s-k%d", variantKey, keyIdx)
					session.Keys[kID] = resolved
					newURL := fmt.Sprintf(`%s/stream/%s/%s/key/%d`, p.BaseURL, sessionID, variantKey, keyIdx)
					keyIdx++
					return fmt.Sprintf(`URI="%s"`, newURL)
				})
			}
			return line
		}

		segmentURL := resolvePlaylistURL(variantURL, trimmed)
		index := len(segments)
		segments = append(segments, VibeSegment{URL: segmentURL})
		return fmt.Sprintf("%s/stream/%s/%s/seg/%d", p.BaseURL, sessionID, variantKey, index)
	})

	session.Variants[variantKey] = segments
	writePlaylist(w, rewritten)
}

func (p *VibeProxy) serveSegment(w http.ResponseWriter, r *http.Request, session *VibeSession, variantKey, indexText string) {
	index, err := strconv.Atoi(indexText)
	if err != nil || index < 0 {
		http.NotFound(w, r)
		return
	}

	session.Mu.Lock()
	segments, ok := session.Variants[variantKey]
	session.Mu.Unlock()

	if !ok || index >= len(segments) {
		http.NotFound(w, r)
		return
	}

	data, err := fetchHTTPWithRefererRetry(p.client(), segments[index].URL, session.Referer, 3)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	body := stripPNGWrapper(data)
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

func (p *VibeProxy) serveKey(w http.ResponseWriter, r *http.Request, session *VibeSession, variantKey, indexText string) {
	keyID := fmt.Sprintf("%s-k%s", variantKey, indexText)

	session.Mu.Lock()
	keyURL, ok := session.Keys[keyID]
	session.Mu.Unlock()

	if !ok {
		http.NotFound(w, r)
		return
	}

	data, err := fetchHTTPWithRefererRetry(p.client(), keyURL, session.Referer, 2)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// EnsureMpvScript extracts the embedded goovie_skip.lua to the user configuration directory if needed.
func EnsureMpvScript() string {
	scriptPath := filepath.Join(config.GoovieDir(), "scripts", "goovie_skip.lua")
	_ = os.MkdirAll(filepath.Dir(scriptPath), 0755)

	data, err := assets.EmbeddedFiles.ReadFile("scripts/goovie_skip.lua")
	if err == nil {
		_ = os.WriteFile(scriptPath, data, 0644)
		return scriptPath
	}
	return ""
}

func isLinuxWayland() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	return os.Getenv("WAYLAND_DISPLAY") != "" ||
		strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland")
}

// BuildMpvArgs constructs standard streaming arguments for MPV with caching, anti-stutter flags, and skip script.
func BuildMpvArgs(target string, cacheMB int, subtitleURL string, referer string) []string {
	return BuildMpvArgsWithResume(target, cacheMB, subtitleURL, referer, 0)
}

// BuildMpvArgsWithResume constructs MPV streaming arguments including optional start offset for resuming.
func BuildMpvArgsWithResume(target string, cacheMB int, subtitleURL string, referer string, startPos float64) []string {
	if cacheMB <= 0 {
		cacheMB = config.GetDownloadCacheMB()
	}
	backBytes := cacheMB / 4
	if backBytes < 32 {
		backBytes = 32
	}

	args := []string{
		fmt.Sprintf("--demuxer-max-bytes=%dMiB", cacheMB),
		fmt.Sprintf("--demuxer-max-back-bytes=%dMiB", backBytes),
		"--cache=yes",
		"--cache-secs=3600",
		"--cache-pause=yes",
		"--cache-pause-wait=4",
		"--cache-pause-initial=yes",
		"--stream-lavf-o=reconnect=1,reconnect_streamed=1,reconnect_on_network_error=1,reconnect_delay_max=5",
		"--save-position-on-quit=yes",
		"--sub-auto=fuzzy",
		"--demuxer-mkv-subtitle-preroll=yes",
	}

	// Strictly Linux Wayland only: avoids Hyprland 1s fullscreen black screen and hidden-workspace cache stall
	if isLinuxWayland() && config.IsWaylandCompatEnabled() {
		args = append(args,
			"--wayland-content-type=none",
			"--wayland-internal-vsync=no",
		)
	}

	if startPos > 0 {
		args = append(args, fmt.Sprintf("--start=%.2f", startPos))
	}

	if scriptPath := EnsureMpvScript(); scriptPath != "" {
		args = append(args, "--script="+scriptPath)
		mode := config.SkipIntroMode
		if mode == "" {
			mode = "prompt"
		}
		posFile := filepath.ToSlash(filepath.Join(config.GoovieDir(), "last_pos.json"))
		args = append(args,
			"--script-opts-append=goovie-skip_mode="+mode,
			"--script-opts-append=goovie-pos_file="+posFile,
		)
		ts := GetSkipTimestamps()
		if ts.OpStart >= 0 && ts.OpEnd > ts.OpStart {
			args = append(args,
				fmt.Sprintf("--script-opts-append=goovie-op_start=%.2f", ts.OpStart),
				fmt.Sprintf("--script-opts-append=goovie-op_end=%.2f", ts.OpEnd),
			)
		}
		if ts.EdStart >= 0 && ts.EdEnd > ts.EdStart {
			args = append(args,
				fmt.Sprintf("--script-opts-append=goovie-ed_start=%.2f", ts.EdStart),
				fmt.Sprintf("--script-opts-append=goovie-ed_end=%.2f", ts.EdEnd),
			)
		}
	}

	if referer != "" {
		args = append(args, "--referrer="+referer)
	}
	if subtitleURL != "" {
		args = append(args, "--sub-file="+subtitleURL)
	}
	args = append(args, target)
	return args
}

// tailBuffer keeps only the last maxBytes written so mpv stderr errors are diagnosable without unbounded memory use.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (tb *tailBuffer) Write(p []byte) (int, error) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.buf = append(tb.buf, p...)
	if len(tb.buf) > tb.max {
		tb.buf = append([]byte(nil), tb.buf[len(tb.buf)-tb.max:]...)
	}
	return len(p), nil
}

func (tb *tailBuffer) String() string {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	return strings.TrimSpace(string(tb.buf))
}

func runMpvCommand(mpvBin string, args []string) error {
	c := exec.Command(mpvBin, args...)
	stderrTail := &tailBuffer{max: 4096}
	c.Stdout = io.Discard
	c.Stderr = stderrTail

	activeProcMu.Lock()
	activePlayerCmd = c
	activeProcMu.Unlock()

	err := c.Run()

	activeProcMu.Lock()
	if activePlayerCmd == c {
		activePlayerCmd = nil
	}
	activeProcMu.Unlock()

	if err != nil {
		msg := stderrTail.String()
		if msg != "" {
			lines := strings.Split(msg, "\n")
			lastLine := strings.TrimSpace(lines[len(lines)-1])
			if lastLine != "" {
				return fmt.Errorf("%w (%s)", err, lastLine)
			}
		}
		return err
	}
	return nil
}

func LaunchPlayer(target string, fileIndex string, referer string, subtitleURL string) tea.Cmd {
	return LaunchPlayerWithResume(target, fileIndex, referer, subtitleURL, 0)
}

// LaunchPlayerWithResume launches the media player with an optional starting position offset for instant continuation.
func LaunchPlayerWithResume(target string, fileIndex string, referer string, subtitleURL string, startPos float64) tea.Cmd {
	mpvBin := "mpv"
	if p := sysutil.FindMPVExecutable(); p != "" {
		mpvBin = p
	}

	cacheMB := config.GetDownloadCacheMB()

	if strings.HasPrefix(target, "http") {
		args := BuildMpvArgsWithResume(target, cacheMB, subtitleURL, referer, startPos)
		return func() tea.Msg {
			return PlayerFinishedMsg{Err: runMpvCommand(mpvBin, args)}
		}
	}

	// Torrent path: stream via pure Go bittorrent engine directly into MPV
	return func() tea.Msg {
		engine, err := bittorrent.GetGlobalEngine()
		if err != nil {
			return PlayerFinishedMsg{Err: fmt.Errorf("failed to start torrent engine: %w", err)}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		activeProcMu.Lock()
		activePlayerCancel = cancel
		activeProcMu.Unlock()
		defer func() {
			cancel()
			activeProcMu.Lock()
			activePlayerCancel = nil
			activeProcMu.Unlock()
		}()

		idx := -1
		if fileIndex != "" {
			idx, _ = strconv.Atoi(fileIndex)
		}

		session, err := engine.StartStreamServer(ctx, target, idx)
		if err != nil {
			return PlayerFinishedMsg{Err: fmt.Errorf("failed to start stream: %w", err)}
		}

		activeProcMu.Lock()
		activeStreamSess = session
		activeProcMu.Unlock()
		defer func() {
			session.Close()
			activeProcMu.Lock()
			if activeStreamSess == session {
				activeStreamSess = nil
			}
			activeProcMu.Unlock()
		}()

		args := BuildMpvArgsWithResume(session.StreamURL, cacheMB, subtitleURL, referer, startPos)
		return PlayerFinishedMsg{Err: runMpvCommand(mpvBin, args)}
	}
}
