package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bubble-stream/internal/config"
)

func TestCompareSemver(t *testing.T) {
	if CompareSemver("v1.2.0", "1.1.1") <= 0 {
		t.Error("expected v1.2.0 > 1.1.1")
	}
	if CompareSemver("v1.1.0", "v1.1.0") != 0 {
		t.Error("expected v1.1.0 == v1.1.0")
	}
	if CompareSemver("1.0.30", "v1.1.0") >= 0 {
		t.Error("expected 1.0.30 < v1.1.0")
	}
}

func TestCheckForUpdate_CachesFor24Hours(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config.CheckUpdates = true

	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_ = json.NewEncoder(w).Encode(map[string]string{
			"tag_name": "v1.2.0",
			"html_url": "https://github.com/G00VIE/Goovie/releases/tag/v1.2.0",
		})
	}))
	defer srv.Close()

	origURL := LatestReleaseURL
	LatestReleaseURL = srv.URL
	defer func() { LatestReleaseURL = origURL }()

	info, err := CheckForUpdate(context.Background(), "1.1.0")
	if err != nil {
		t.Fatalf("CheckForUpdate failed: %v", err)
	}
	if !info.Available || info.LatestVersion != "v1.2.0" {
		t.Fatalf("expected update available v1.2.0, got %+v", info)
	}
	if hits != 1 {
		t.Fatalf("expected 1 HTTP hit, got %d", hits)
	}

	// Second call within 24h must hit disk cache, not network
	info2, err := CheckForUpdate(context.Background(), "1.1.0")
	if err != nil || !info2.Available || hits != 1 {
		t.Fatalf("expected cached result with 1 total hit, got hits=%d err=%v info=%+v", hits, err, info2)
	}

	// Dev versions silently skip
	devInfo, err := CheckForUpdate(context.Background(), "dev")
	if err != nil || devInfo.Available {
		t.Fatalf("expected dev version to skip update notice, got %+v err=%v", devInfo, err)
	}
}

func TestDetectInstallMethod(t *testing.T) {
	cases := map[string]InstallMethod{
		"/home/user/.local/pipx/venvs/goovie/lib/python3.12/site-packages/goovie/bin/goovie": InstallPyPI,
		"/opt/homebrew/Cellar/goovie/1.1.0/bin/goovie":                                       InstallHomebrew,
		"C:\\Users\\me\\scoop\\apps\\goovie\\current\\goovie.exe":                            InstallScoop,
		"/home/user/.local/bin/goovie":                                                       InstallStandalone,
	}
	for path, want := range cases {
		if got := DetectInstallMethod(path); got != want {
			t.Errorf("DetectInstallMethod(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestExtractBinaryAndChecksum(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	payload := []byte("#!/bin/sh\necho goovie 1.2.0\n")
	_ = tw.WriteHeader(&tar.Header{Name: "goovie", Mode: 0755, Size: int64(len(payload)), Typeflag: tar.TypeReg, ModTime: time.Now()})
	_, _ = tw.Write(payload)
	_ = tw.Close()
	_ = gz.Close()

	sum := sha256.Sum256(buf.Bytes())
	sumText := hex.EncodeToString(sum[:]) + "  goovie_1.2.0_linux_amd64.tar.gz\n"
	if got := expectedChecksum(sumText, "goovie_1.2.0_linux_amd64.tar.gz"); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("checksum parse mismatch: got %q", got)
	}

	extracted, err := extractBinaryFromArchive(buf.Bytes(), false, "goovie")
	if err != nil || !strings.Contains(string(extracted), "goovie 1.2.0") {
		t.Fatalf("extractBinaryFromArchive failed: err=%v data=%q", err, string(extracted))
	}

	tmpBin := filepath.Join(t.TempDir(), "goovie")
	_ = os.WriteFile(tmpBin, []byte("old"), 0755)
	if err := replaceBinary(tmpBin, extracted); err != nil {
		t.Fatalf("replaceBinary failed: %v", err)
	}
	after, _ := os.ReadFile(tmpBin)
	if string(after) != string(payload) {
		t.Fatalf("unexpected replaced binary contents: %q", string(after))
	}
}
