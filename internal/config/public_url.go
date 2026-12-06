package config

import (
	"errors"
	"net/url"
	"strings"
)

var errPublicURL = errors.New(`publicUrl: must be the full address of the web UI starting with http:// or https://, such as "https://sync.example.com", without credentials, query or fragment`)

func normalizePublicURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return "", errPublicURL
	}

	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return "", errPublicURL
	}

	return strings.TrimRight(parsed.String(), "/"), nil
}
