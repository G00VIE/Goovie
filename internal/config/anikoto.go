package config

import "strings"

// GetAnikotoBaseURL returns the active Anikoto base URL (without a trailing slash).
func GetAnikotoBaseURL() string {
	configMu.Lock()
	defer configMu.Unlock()
	return strings.TrimRight(AnikotoBaseURL, "/")
}

// SetAnikotoBaseURL updates the active Anikoto base URL (e.g. after a domain redirect).
func SetAnikotoBaseURL(baseURL string) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return
	}
	configMu.Lock()
	AnikotoBaseURL = trimmed
	configMu.Unlock()
}
