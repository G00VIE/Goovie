package updater

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"bubble-stream/internal/config"
)

var (
	// LatestReleaseURL queries the latest Goovie GitHub Release (overridable in tests).
	LatestReleaseURL = "https://api.github.com/repos/G00VIE/Goovie/releases/latest"
	// ReleaseDownloadBaseURL is the base download URL for Goovie release archives (overridable in tests).
	ReleaseDownloadBaseURL = "https://github.com/G00VIE/Goovie/releases/download"
	// CheckCacheTTL limits background GitHub API checks to once per 24 hours.
	CheckCacheTTL = 24 * time.Hour
)

// InstallMethod describes how Goovie was installed on the current machine.
type InstallMethod string

const (
	InstallStandalone InstallMethod = "standalone"
	InstallFlatpak    InstallMethod = "flatpak"
	InstallPyPI       InstallMethod = "pypi"
	InstallHomebrew   InstallMethod = "homebrew"
	InstallScoop      InstallMethod = "scoop"
	InstallSystemPkg  InstallMethod = "system"
)

// UpdateInfo summarizes the outcome of a version check.
type UpdateInfo struct {
	CurrentVersion string    `json:"currentVersion,omitempty"`
	LatestVersion  string    `json:"latestVersion"`
	ReleaseURL     string    `json:"releaseUrl,omitempty"`
	Available      bool      `json:"-"`
	CheckedAt      time.Time `json:"checkedAt"`
}

func cachePath() string {
	return filepath.Join(config.GoovieDir(), "update_check.json")
}

// CompareSemver compares two semantic versions ("v1.2.0", "1.1.1", etc.).
// Returns +1 if a > b, -1 if a < b, 0 if equal.
func CompareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func parseSemver(v string) [3]int {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err == nil {
			out[i] = n
		}
	}
	return out
}

func isDevVersion(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	return s == "" || s == "dev" || strings.Contains(s, "-dev")
}

func fetchLatestRelease(ctx context.Context) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, LatestReleaseURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Goovie-Updater")

	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("release check returned HTTP %d", resp.StatusCode)
	}
	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", "", err
	}
	if payload.TagName == "" {
		return "", "", fmt.Errorf("latest release tag missing")
	}
	return payload.TagName, payload.HTMLURL, nil
}

// CheckForUpdate gently checks if a newer version is available, caching for 24h so startup stays instant.
func CheckForUpdate(ctx context.Context, currentVersion string) (*UpdateInfo, error) {
	if !config.IsUpdateCheckEnabled() || isDevVersion(currentVersion) {
		return &UpdateInfo{CurrentVersion: currentVersion, Available: false}, nil
	}

	cp := cachePath()
	if raw, err := os.ReadFile(cp); err == nil {
		var cached UpdateInfo
		if json.Unmarshal(raw, &cached) == nil && cached.LatestVersion != "" && time.Since(cached.CheckedAt) < CheckCacheTTL {
			cached.CurrentVersion = currentVersion
			cached.Available = CompareSemver(cached.LatestVersion, currentVersion) > 0
			return &cached, nil
		}
	}

	latest, relURL, err := fetchLatestRelease(ctx)
	if err != nil {
		return nil, err
	}
	info := &UpdateInfo{
		CurrentVersion: currentVersion,
		LatestVersion:  latest,
		ReleaseURL:     relURL,
		Available:      CompareSemver(latest, currentVersion) > 0,
		CheckedAt:      time.Now().UTC(),
	}
	if data, mErr := json.MarshalIndent(info, "", "  "); mErr == nil {
		_ = os.MkdirAll(filepath.Dir(cp), 0755)
		_ = os.WriteFile(cp, data, 0644)
	}
	return info, nil
}

// DetectInstallMethod infers how Goovie was installed from the executable path and environment.
func DetectInstallMethod(exePath string) InstallMethod {
	if _, err := os.Stat("/.flatpak-info"); err == nil {
		return InstallFlatpak
	}
	norm := strings.ReplaceAll(strings.ToLower(exePath), "\\", "/")
	switch {
	case strings.Contains(norm, "/site-packages/") || strings.Contains(norm, "/dist-packages/") || strings.Contains(norm, "/pipx/") || strings.Contains(norm, "/uv/tools/"):
		return InstallPyPI
	case strings.Contains(norm, "/cellar/") || strings.Contains(norm, "/homebrew/") || strings.Contains(norm, "/linuxbrew/"):
		return InstallHomebrew
	case strings.Contains(norm, "/scoop/apps/"):
		return InstallScoop
	case runtime.GOOS == "linux" && (norm == "/usr/bin/goovie" || norm == "/bin/goovie"):
		return InstallSystemPkg
	default:
		return InstallStandalone
	}
}

// UpgradeGuidance returns the friendly package-manager upgrade command for managed installs.
func UpgradeGuidance(method InstallMethod) string {
	switch method {
	case InstallFlatpak:
		return "flatpak update io.github.g00vie.Goovie"
	case InstallPyPI:
		return "pipx upgrade goovie   (or: pip install -U goovie)"
	case InstallHomebrew:
		return "brew upgrade goovie"
	case InstallScoop:
		return "scoop update goovie"
	case InstallSystemPkg:
		return linuxDistroUpgradeCmd()
	default:
		return "goovie --update"
	}
}

func linuxDistroUpgradeCmd() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "Use your system package manager or download the latest package from https://github.com/G00VIE/Goovie/releases"
	}
	lower := strings.ToLower(string(data))
	switch {
	case strings.Contains(lower, "id=fedora") || strings.Contains(lower, "id_like=\"fedora") || strings.Contains(lower, "id=rhel") || strings.Contains(lower, "id=rocky") || strings.Contains(lower, "id=almalinux"):
		return "sudo dnf upgrade goovie   (or download the new .rpm from Releases)"
	case strings.Contains(lower, "id=ubuntu") || strings.Contains(lower, "id=debian") || strings.Contains(lower, "id_like=debian") || strings.Contains(lower, "id_like=ubuntu"):
		return "sudo apt update && sudo apt upgrade goovie   (or install the new .deb from Releases)"
	case strings.Contains(lower, "id=arch") || strings.Contains(lower, "id_like=arch") || strings.Contains(lower, "id=cachyos") || strings.Contains(lower, "id=manjaro"):
		return "yay -Syu goovie-bin   (or: paru -Syu goovie-bin)"
	case strings.Contains(lower, "id=alpine"):
		return "sudo apk upgrade goovie"
	default:
		return "Use your distro package manager or download the latest release from https://github.com/G00VIE/Goovie/releases"
	}
}

func archiveNameFor(tag, goos, goarch string) string {
	ver := strings.TrimPrefix(strings.TrimPrefix(tag, "v"), "V")
	ext := "tar.gz"
	if goos == "windows" {
		ext = "zip"
	}
	return fmt.Sprintf("goovie_%s_%s_%s.%s", ver, goos, goarch, ext)
}

func expectedChecksum(checksumText, filename string) string {
	for _, line := range strings.Split(checksumText, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == filename {
			return strings.ToLower(fields[0])
		}
	}
	return ""
}

func extractBinaryFromArchive(archiveBytes []byte, isZip bool, binName string) ([]byte, error) {
	if isZip {
		zr, err := zip.NewReader(bytes.NewReader(archiveBytes), int64(len(archiveBytes)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if filepath.Base(f.Name) == binName {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(rc)
			}
		}
		return nil, fmt.Errorf("%s not found in zip archive", binName)
	}

	gz, err := gzip.NewReader(bytes.NewReader(archiveBytes))
	if err != nil {
		return nil, err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if filepath.Base(hdr.Name) == binName && hdr.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
	return nil, fmt.Errorf("%s not found in tar.gz archive", binName)
}

func replaceBinary(exePath string, newBytes []byte) error {
	dir := filepath.Dir(exePath)
	tmp, err := os.CreateTemp(dir, ".goovie-update-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(newBytes); err != nil {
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
	if runtime.GOOS != "windows" {
		_ = os.Chmod(tmpPath, 0755)
	}

	if runtime.GOOS == "windows" {
		oldPath := exePath + ".old"
		_ = os.Remove(oldPath)
		if err := os.Rename(exePath, oldPath); err != nil {
			return err
		}
		if err := os.Rename(tmpPath, exePath); err != nil {
			_ = os.Rename(oldPath, exePath)
			return err
		}
		cleanup = false
		return nil
	}

	if err := os.Rename(tmpPath, exePath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// RunInteractiveUpdate checks for the latest release and guides or updates Goovie cleanly.
func RunInteractiveUpdate(currentVersion string, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	fmt.Fprintf(out, "Checking for Goovie updates (current: %s)...\n", currentVersion)
	latest, relURL, err := fetchLatestRelease(ctx)
	if err != nil {
		return fmt.Errorf("could not check latest release: %w", err)
	}

	if !isDevVersion(currentVersion) && CompareSemver(latest, currentVersion) <= 0 {
		fmt.Fprintf(out, "✓ You're already up to date (%s).\n", currentVersion)
		return nil
	}

	fmt.Fprintf(out, "✨ New version available: %s (current: %s)\n", latest, currentVersion)
	if relURL != "" {
		fmt.Fprintf(out, "   Release notes: %s\n", relURL)
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot locate current executable: %w", err)
	}
	if resolved, rErr := filepath.EvalSymlinks(exePath); rErr == nil {
		exePath = resolved
	}

	method := DetectInstallMethod(exePath)
	if method != InstallStandalone {
		fmt.Fprintf(out, "\nGoovie is managed via %s. To update cleanly, run:\n  %s\n", method, UpgradeGuidance(method))
		return nil
	}

	fmt.Fprintf(out, "\nDownload and install %s into %s? [Y/n]: ", latest, exePath)
	reader := bufio.NewReader(in)
	ans, _ := reader.ReadString('\n')
	ans = strings.ToLower(strings.TrimSpace(ans))
	if ans != "" && ans != "y" && ans != "yes" {
		fmt.Fprintln(out, "No worries — skipped update.")
		return nil
	}

	archiveName := archiveNameFor(latest, runtime.GOOS, runtime.GOARCH)
	base := strings.TrimRight(ReleaseDownloadBaseURL, "/") + "/" + latest
	client := &http.Client{Timeout: 60 * time.Second}

	dlBytes := func(u string) ([]byte, error) {
		req, rErr := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if rErr != nil {
			return nil, rErr
		}
		req.Header.Set("User-Agent", "Goovie-Updater")
		resp, rErr := client.Do(req)
		if rErr != nil {
			return nil, rErr
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("download %s returned HTTP %d", u, resp.StatusCode)
		}
		return io.ReadAll(resp.Body)
	}

	fmt.Fprintf(out, "Downloading %s...\n", archiveName)
	archiveData, err := dlBytes(base + "/" + archiveName)
	if err != nil {
		return err
	}
	sumData, err := dlBytes(base + "/checksums.txt")
	if err != nil {
		return fmt.Errorf("failed to download checksums.txt: %w", err)
	}

	expected := expectedChecksum(string(sumData), archiveName)
	if expected == "" {
		return fmt.Errorf("checksum entry for %s not found in checksums.txt", archiveName)
	}
	actualSum := sha256.Sum256(archiveData)
	actual := hex.EncodeToString(actualSum[:])
	if actual != expected {
		return fmt.Errorf("SHA256 mismatch for %s (expected %s, got %s)", archiveName, expected, actual)
	}
	fmt.Fprintln(out, "✓ Verified SHA256 checksum.")

	binName := "goovie"
	if runtime.GOOS == "windows" {
		binName = "goovie.exe"
	}
	binBytes, err := extractBinaryFromArchive(archiveData, runtime.GOOS == "windows", binName)
	if err != nil {
		return err
	}

	if err := replaceBinary(exePath, binBytes); err != nil {
		return fmt.Errorf("failed to replace binary at %s: %w", exePath, err)
	}

	// Refresh cached update file so banner clears immediately
	info := UpdateInfo{CurrentVersion: latest, LatestVersion: latest, ReleaseURL: relURL, CheckedAt: time.Now().UTC()}
	if data, mErr := json.MarshalIndent(info, "", "  "); mErr == nil {
		_ = os.MkdirAll(filepath.Dir(cachePath()), 0755)
		_ = os.WriteFile(cachePath(), data, 0644)
	}

	fmt.Fprintf(out, "✓ Updated Goovie to %s!\n", latest)
	return nil
}
