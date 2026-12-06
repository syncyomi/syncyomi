package changelog

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"sync"
	"time"
)

type ChangeType string

const (
	TypeFeature  ChangeType = "feature"
	TypeFix      ChangeType = "fix"
	TypeDocs     ChangeType = "docs"
	TypeInternal ChangeType = "internal"
)

type Entry struct {
	Type              ChangeType `json:"type"`
	Text              string     `json:"text"`
	Author            string     `json:"author"`
	PR                int        `json:"pr"`
	FirstContribution bool       `json:"first_contribution"`
}

type Release struct {
	Version string  `json:"version"`
	Date    string  `json:"date"`
	Entries []Entry `json:"entries"`
}

//go:embed releases.json
var releasesJSON []byte

var embeddedReleases = sync.OnceValues(func() ([]Release, error) {
	return ParseReleases(releasesJSON)
})

var versionPattern = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

type version [3]int

func parseVersion(s string) (version, error) {
	match := versionPattern.FindStringSubmatch(s)
	if match == nil {
		return version{}, fmt.Errorf("version %q is not MAJOR.MINOR.PATCH", s)
	}
	var v version
	for i := range v {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return version{}, fmt.Errorf("version %q: %w", s, err)
		}
		v[i] = n
	}
	return v, nil
}

func (v version) compare(other version) int {
	for i := range v {
		if v[i] != other[i] {
			return v[i] - other[i]
		}
	}
	return 0
}

func (t ChangeType) valid() bool {
	switch t {
	case TypeFeature, TypeFix, TypeDocs, TypeInternal:
		return true
	}
	return false
}

func Releases() ([]Release, error) {
	return embeddedReleases()
}

func ParseReleases(data []byte) ([]Release, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var releases []Release
	if err := decoder.Decode(&releases); err != nil {
		return nil, fmt.Errorf("decode releases: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("decode releases: unexpected data after the array")
	}
	if err := validateReleases(releases); err != nil {
		return nil, err
	}
	for i := range releases {
		if releases[i].Entries == nil {
			releases[i].Entries = []Entry{}
		}
	}
	return releases, nil
}

func validateReleases(releases []Release) error {
	var previous version
	for i, release := range releases {
		current, err := parseVersion(release.Version)
		if err != nil {
			return err
		}
		if i > 0 && current.compare(previous) >= 0 {
			return fmt.Errorf("release %s must be older than %s: newest first, no duplicates", release.Version, releases[i-1].Version)
		}
		previous = current

		if _, err := time.Parse(time.DateOnly, release.Date); err != nil {
			return fmt.Errorf("release %s: date %q is not YYYY-MM-DD", release.Version, release.Date)
		}
		for _, entry := range release.Entries {
			if !entry.Type.valid() {
				return fmt.Errorf("release %s: unknown entry type %q", release.Version, entry.Type)
			}
			if entry.Text == "" {
				return fmt.Errorf("release %s: an entry has no text", release.Version)
			}
			if entry.PR < 0 {
				return fmt.Errorf("release %s: entry %q has a negative pr", release.Version, entry.Text)
			}
		}
	}
	return nil
}

func MarshalReleases(releases []Release) ([]byte, error) {
	releases = append([]Release{}, releases...)
	for i := range releases {
		if releases[i].Entries == nil {
			releases[i].Entries = []Entry{}
		}
	}

	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(releases); err != nil {
		return nil, fmt.Errorf("encode releases: %w", err)
	}
	return out.Bytes(), nil
}
