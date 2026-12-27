package player

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"bubble-stream/internal/config"
	"bubble-stream/internal/prowlarr"
	tea "github.com/charmbracelet/bubbletea"
)

type ShowResult struct {
	Slug  string
	Title string
}
type EpisodeResult struct {
	ID    string
	Num   string
	Token string
}
type ServerResult struct {
	Name   string
	LinkID string
}
type AjaxResponse struct {
	Status int    `json:"status"`
	Result string `json:"result"`
}
type SourceResponse struct {
	Status int `json:"status"`
	Result struct {
		URL string `json:"url"`
	} `json:"result"`
}
type GetSourcesResponse struct {
	Sources struct {
		File string `json:"file"`
	} `json:"sources"`
	Enc    string `json:"enc"`
	Intro  struct {
		Start int `json:"start"`
		End   int `json:"end"`
	} `json:"intro"`
	Outro  struct {
		Start int `json:"start"`
		End   int `json:"end"`
	} `json:"outro"`
	Tracks []struct {
		File  string `json:"file"`
		Label string `json:"label"`
		Kind  string `json:"kind"`
	} `json:"tracks"`
}

const (
	sourceEncKey   = "i?LMTAx0Q6,:}50U"
	sourceEncIV    = "W0;27ToaUpl_P%'c"
	cdnTokenSecret = "MpCdnT0k3n!9f2K#xQ7vL5mR8wN1pY4s"
)

func padKey(key string, length int) []byte {
	k := []byte(key)
	res := make([]byte, length)
	copy(res, k)
	return res
}

func b64UrlDecode(s string) ([]byte, error) {
	s = strings.ReplaceAll(s, "-", "+")
	s = strings.ReplaceAll(s, "_", "/")
	if rem := len(s) % 4; rem != 0 {
		s += strings.Repeat("=", 4-rem)
	}
	return base64.StdEncoding.DecodeString(s)
}

func b64UrlEncode(data []byte) string {
	s := base64.StdEncoding.EncodeToString(data)
	s = strings.ReplaceAll(s, "+", "-")
	s = strings.ReplaceAll(s, "/", "_")
	return strings.TrimRight(s, "=")
}

func decryptSourcesEnc(enc string) (string, error) {
	ciphertext, err := b64UrlDecode(enc)
	if err != nil {
		return "", fmt.Errorf("b64 decode failed: %v", err)
	}

	key := padKey(sourceEncKey, 32)
	iv := padKey(sourceEncIV, 16)

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	if len(ciphertext)%aes.BlockSize != 0 {
		return "", fmt.Errorf("ciphertext length %d not a multiple of %d", len(ciphertext), aes.BlockSize)
	}

	mode := cipher.NewCBCDecrypter(block, iv)
	plaintext := make([]byte, len(ciphertext))
	mode.CryptBlocks(plaintext, ciphertext)

	if len(plaintext) == 0 {
		return "", fmt.Errorf("empty plaintext")
	}
	padLen := int(plaintext[len(plaintext)-1])
	if padLen > 0 && padLen <= aes.BlockSize && padLen <= len(plaintext) {
		plaintext = plaintext[:len(plaintext)-padLen]
	}

	return string(plaintext), nil
}

func attachCdnToken(streamURL string) string {
	if strings.Contains(streamURL, "token=") {
		return streamURL
	}
	return signCdnTokenURL(streamURL)
}

func refreshCdnToken(streamURL string) string {
	rePath := regexp.MustCompile(`/([a-f0-9]{32})/([a-f0-9]{32})/`)
	if !rePath.MatchString(streamURL) {
		return streamURL
	}
	parsed, err := url.Parse(streamURL)
	if err != nil {
		return streamURL
	}
	q := parsed.Query()
	q.Del("token")
	parsed.RawQuery = q.Encode()
	return signCdnTokenURL(parsed.String())
}

func signCdnTokenURL(streamURL string) string {
	re := regexp.MustCompile(`/([a-f0-9]{32})/([a-f0-9]{32})/`)
	matches := re.FindStringSubmatch(streamURL)
	if len(matches) < 3 {
		return streamURL
	}
	pathKey := strings.ToLower(matches[1]) + "/" + strings.ToLower(matches[2])
	expires := time.Now().Unix() + 90
	payload := fmt.Sprintf("%d|%s", expires, pathKey)

	mac := hmac.New(sha256.New, []byte(cdnTokenSecret))
	mac.Write([]byte(payload))
	sig := mac.Sum(nil)

	token := b64UrlEncode([]byte(payload)) + "." + b64UrlEncode(sig)
	sep := "?"
	if strings.Contains(streamURL, "?") {
		sep = "&"
	}
	return streamURL + sep + "token=" + url.QueryEscape(token)
}

type AnikotoShowsMsg []ShowResult
type AnikotoEpsMsg struct {
	Eps      []EpisodeResult
	WatchURL string
}
type AnikotoServersMsg []ServerResult
type AnikotoStreamMsg struct {
	M3u8URL     string
	Referer     string
	SubtitleURL string
}

var anikotoShowRE = regexp.MustCompile(`class="name d-title"\s+href="(?:https?://[^/"]+)?/watch/([^/"]+)(?:/ep-\d+)?"[^>]*>([^<]+)</a>`)

func parseAnikotoShows(body string) []ShowResult {
	matches := anikotoShowRE.FindAllStringSubmatch(body, -1)
	seenSlugs := make(map[string]bool)
	var shows []ShowResult
	for _, m := range matches {
		slug := m[1]
		title := strings.TrimSpace(html.UnescapeString(m[2]))
		if !seenSlugs[slug] {
			seenSlugs[slug] = true
			shows = append(shows, ShowResult{Slug: slug, Title: title})
		}
	}
	return shows
}

func fetchHTTPWithFinalURL(client *http.Client, reqURL string, referer string, xRequestedWith bool) ([]byte, string, error) {
	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", config.UserAgent)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if xRequestedWith {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("HTTP error: %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	finalURL := reqURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return body, finalURL, nil
}

func fetchHTTP(client *http.Client, reqURL string, referer string, xRequestedWith bool) ([]byte, error) {
	body, _, err := fetchHTTPWithFinalURL(client, reqURL, referer, xRequestedWith)
	return body, err
}

func adoptAnikotoOrigin(finalURL string) {
	parsed, err := url.Parse(finalURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return
	}
	config.SetAnikotoBaseURL(parsed.Scheme + "://" + parsed.Host)
}

func FetchAnikotoShowsCmd(query string) tea.Cmd {
	return func() tea.Msg {
		client := &http.Client{Jar: GlobalJar, Timeout: 15 * time.Second}
		searchURL := fmt.Sprintf("%s/filter?keyword=%s", config.GetAnikotoBaseURL(), url.QueryEscape(query))
		bodyBytes, finalURL, err := fetchHTTPWithFinalURL(client, searchURL, "", false)
		if err != nil {
			return prowlarr.ErrMsg{Err: fmt.Errorf("Anikoto search failed: %v", err)}
		}
		adoptAnikotoOrigin(finalURL)

		shows := parseAnikotoShows(string(bodyBytes))
		if len(shows) == 0 {
			return prowlarr.ErrMsg{Err: fmt.Errorf("no matching shows found on Anikoto for '%s'", query)}
		}
		return AnikotoShowsMsg(shows)
	}
}

func FetchAnikotoEpisodesCmd(slug string) tea.Cmd {
	return func() tea.Msg {
		client := &http.Client{Jar: GlobalJar, Timeout: 15 * time.Second}
		watchPageURL := fmt.Sprintf("%s/watch/%s", config.GetAnikotoBaseURL(), slug)
		watchPageBytes, finalURL, err := fetchHTTPWithFinalURL(client, watchPageURL, "", false)
		if err != nil {
			return prowlarr.ErrMsg{Err: fmt.Errorf("failed to fetch Anikoto watch page")}
		}
		adoptAnikotoOrigin(finalURL)
		watchPageURL = finalURL

		idRE := regexp.MustCompile(`id="watch-main"[^>]*data-id="(\d+)"`)
		idMatch := idRE.FindStringSubmatch(string(watchPageBytes))
		if len(idMatch) < 2 {
			return prowlarr.ErrMsg{Err: fmt.Errorf("could not resolve show ID on Anikoto")}
		}
		showID := idMatch[1]

		episodeListURL := fmt.Sprintf("%s/ajax/episode/list/%s", config.GetAnikotoBaseURL(), showID)
		epListBytes, err := fetchHTTP(client, episodeListURL, watchPageURL, true)
		if err != nil {
			return prowlarr.ErrMsg{Err: fmt.Errorf("failed to fetch episode list")}
		}

		var ajaxRes AjaxResponse
		if err := json.Unmarshal(epListBytes, &ajaxRes); err != nil {
			return prowlarr.ErrMsg{Err: fmt.Errorf("failed to parse Anikoto episode list")}
		}

		epRE := regexp.MustCompile(`data-id="(\d+)"\s+data-num="(\d+)"[^>]*data-ids="([^"]+)"`)
		epMatches := epRE.FindAllStringSubmatch(ajaxRes.Result, -1)
		if len(epMatches) == 0 {
			return prowlarr.ErrMsg{Err: fmt.Errorf("no episodes found on Anikoto")}
		}

		var episodes []EpisodeResult
		for _, m := range epMatches {
			episodes = append(episodes, EpisodeResult{
				ID:    m[1],
				Num:   m[2],
				Token: m[3],
			})
		}
		return AnikotoEpsMsg{Eps: episodes, WatchURL: watchPageURL}
	}
}

func resolveStream(linkID string, watchURL string, mode string) (AnikotoStreamMsg, error) {
	client := &http.Client{Jar: GlobalJar, Timeout: 15 * time.Second}
	getSourceURL := fmt.Sprintf("%s/ajax/server?get=%s", config.GetAnikotoBaseURL(), url.QueryEscape(linkID))
	sourceBytes, err := fetchHTTP(client, getSourceURL, watchURL, true)
	if err != nil {
		return AnikotoStreamMsg{}, fmt.Errorf("failed to get stream embed JSON")
	}

	var sourceRes SourceResponse
	if err := json.Unmarshal(sourceBytes, &sourceRes); err != nil {
		return AnikotoStreamMsg{}, fmt.Errorf("invalid stream embed JSON")
	}
	embedURL := sourceRes.Result.URL
	if embedURL == "" {
		return AnikotoStreamMsg{}, fmt.Errorf("resolved embed URL is empty")
	}

	parsedEmbedURL, err := url.Parse(embedURL)
	if err != nil {
		return AnikotoStreamMsg{}, err
	}
	embedHost := parsedEmbedURL.Host

	playerPageBytes, err := fetchHTTP(client, embedURL, config.GetAnikotoBaseURL()+"/", false)
	if err != nil {
		return AnikotoStreamMsg{}, fmt.Errorf("failed to fetch player webpage")
	}

	mediaIDRE := regexp.MustCompile(`data-id="(\d+)"`)
	mediaIDMatch := mediaIDRE.FindStringSubmatch(string(playerPageBytes))
	if len(mediaIDMatch) < 2 {
		return AnikotoStreamMsg{}, fmt.Errorf("could not find media ID in player HTML")
	}
	mediaID := mediaIDMatch[1]

	finalSourcesURL := fmt.Sprintf("https://%s/stream/getSourcesNew?id=%s&type=%s", embedHost, mediaID, mode)
	finalSourcesBytes, err := fetchHTTP(client, finalSourcesURL, embedURL, true)
	if err != nil {
		return AnikotoStreamMsg{}, fmt.Errorf("failed to fetch final m3u8 sources")
	}

	var finalRes GetSourcesResponse
	if err := json.Unmarshal(finalSourcesBytes, &finalRes); err != nil {
		return AnikotoStreamMsg{}, fmt.Errorf("invalid sources JSON")
	}

	fileURL := finalRes.Sources.File
	if fileURL == "" && finalRes.Enc != "" {
		decrypted, err := decryptSourcesEnc(finalRes.Enc)
		if err == nil {
			var decSources struct {
				File string `json:"file"`
			}
			if json.Unmarshal([]byte(decrypted), &decSources) == nil {
				fileURL = decSources.File
			}
		}
	}

	if fileURL == "" {
		return AnikotoStreamMsg{}, fmt.Errorf("no streaming link resolved from provider")
	}

	fileURL = attachCdnToken(fileURL)

	var subtitleURL string
	var fallbackSubtitle string
	for _, track := range finalRes.Tracks {
		if track.Kind == "captions" {
			if fallbackSubtitle == "" {
				fallbackSubtitle = track.File
			}
			if strings.Contains(strings.ToLower(track.Label), "eng") {
				subtitleURL = track.File
				break
			}
		}
	}
	if subtitleURL == "" {
		subtitleURL = fallbackSubtitle
	}

	referrerBase := parsedEmbedURL.Scheme + "://" + parsedEmbedURL.Host + "/"

	// Verify that the master playlist is accessible
	masterBytes, err := fetchHTTPWithReferer(client, fileURL, referrerBase)
	if err != nil || len(masterBytes) == 0 {
		return AnikotoStreamMsg{}, fmt.Errorf("provider stream master playlist unreachable: %v", err)
	}

	if finalRes.Intro.End > finalRes.Intro.Start || finalRes.Outro.End > finalRes.Outro.Start {
		ts := GetSkipTimestamps()
		if finalRes.Intro.End > finalRes.Intro.Start {
			ts.OpStart = float64(finalRes.Intro.Start)
			ts.OpEnd = float64(finalRes.Intro.End)
		}
		if finalRes.Outro.End > finalRes.Outro.Start {
			ts.EdStart = float64(finalRes.Outro.Start)
			ts.EdEnd = float64(finalRes.Outro.End)
		}
		SetSkipTimestamps(ts)
	}

	return AnikotoStreamMsg{M3u8URL: fileURL, Referer: referrerBase, SubtitleURL: subtitleURL}, nil
}

func RaceAnikotoStreamsCmd(epToken string, mode string, watchURL string) tea.Cmd {
	return func() tea.Msg {
		client := &http.Client{Jar: GlobalJar, Timeout: 15 * time.Second}
		serverListURL := fmt.Sprintf("%s/ajax/server/list?servers=%s", config.GetAnikotoBaseURL(), url.QueryEscape(epToken))
		serverListBytes, err := fetchHTTP(client, serverListURL, watchURL, true)
		if err != nil {
			return prowlarr.ErrMsg{Err: fmt.Errorf("failed to fetch server list")}
		}

		var serverAjax AjaxResponse
		if err := json.Unmarshal(serverListBytes, &serverAjax); err != nil {
			return prowlarr.ErrMsg{Err: fmt.Errorf("failed to parse Anikoto server list")}
		}

		typeBlockStart := fmt.Sprintf(`data-type="%s"`, mode)
		startIdx := strings.Index(serverAjax.Result, typeBlockStart)
		if startIdx == -1 {
			return prowlarr.ErrMsg{Err: fmt.Errorf("mode %s is not available for this episode", strings.ToUpper(mode))}
		}

		blockHTML := serverAjax.Result[startIdx:]
		endIdx := strings.Index(blockHTML, "</ul>")
		if endIdx != -1 {
			blockHTML = blockHTML[:endIdx]
		}

		serverRE := regexp.MustCompile(`<li[^>]*?data-link-id="([^"]+)"[^>]*>([\s\S]*?)</li>`)
		tagRE := regexp.MustCompile(`<[^>]*>`)
		serverMatches := serverRE.FindAllStringSubmatch(blockHTML, -1)
		if len(serverMatches) == 0 {
			return prowlarr.ErrMsg{Err: fmt.Errorf("no servers found for %s mode", mode)}
		}

		var highPriority []string
		var fallback []string
		for _, m := range serverMatches {
			name := strings.ToLower(tagRE.ReplaceAllString(m[2], ""))
			if strings.Contains(name, "vidstream") || strings.Contains(name, "hd") || strings.Contains(name, "mega") {
				highPriority = append(highPriority, m[1])
			} else {
				fallback = append(fallback, m[1])
			}
		}

		raceServers := func(linkIDs []string) (AnikotoStreamMsg, bool) {
			if len(linkIDs) == 0 {
				return AnikotoStreamMsg{}, false
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			resultChan := make(chan AnikotoStreamMsg, len(linkIDs))
			var wg sync.WaitGroup
			for _, linkID := range linkIDs {
				wg.Add(1)
				go func(id string) {
					defer wg.Done()
					if ctx.Err() != nil {
						return
					}
					res, err := resolveStream(id, watchURL, mode)
					if err == nil {
						select {
						case resultChan <- res:
							cancel()
						case <-ctx.Done():
						}
					}
				}(linkID)
			}

			go func() {
				wg.Wait()
				close(resultChan)
			}()

			res, ok := <-resultChan
			return res, ok
		}

		if res, ok := raceServers(highPriority); ok {
			return res
		}
		if res, ok := raceServers(fallback); ok {
			return res
		}

		return prowlarr.ErrMsg{Err: fmt.Errorf("all providers failed to resolve a stream")}
	}
}
