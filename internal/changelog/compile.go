package changelog

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type Pending struct {
	Change
	Author string
	PR     int
}

func Compile(pending []Pending, existing []Release, version, date string) ([]Release, error) {
	target, err := parseVersion(version)
	if err != nil {
		return nil, err
	}
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return nil, fmt.Errorf("date %q is not YYYY-MM-DD", date)
	}

	releases := cloneReleases(existing)
	index := slices.IndexFunc(releases, func(r Release) bool { return r.Version == version })
	if index < 0 {
		releases = append(releases, Release{Version: version, Entries: []Entry{}})
		index = len(releases) - 1
	}
	release := &releases[index]
	release.Date = date
	for _, p := range pending {
		entry := Entry{Type: p.Type, Text: p.Text, Author: p.Author, PR: p.PR}
		if !slices.ContainsFunc(release.Entries, func(e Entry) bool { return sameEntry(e, entry) }) {
			release.Entries = append(release.Entries, entry)
		}
	}

	markFirstContributions(releases, index, target)
	sortNewestFirst(releases)
	return releases, nil
}

func sameEntry(a, b Entry) bool {
	return a.Type == b.Type && a.Text == b.Text && a.PR == b.PR && strings.EqualFold(a.Author, b.Author)
}

func markFirstContributions(releases []Release, index int, target version) {
	seen := map[string]bool{}
	for i, release := range releases {
		if i == index {
			continue
		}
		if v, err := parseVersion(release.Version); err != nil || v.compare(target) > 0 {
			continue
		}
		for _, entry := range release.Entries {
			seen[strings.ToLower(entry.Author)] = true
		}
	}

	entries := releases[index].Entries
	for i := range entries {
		entries[i].FirstContribution = entries[i].Author != "" && !seen[strings.ToLower(entries[i].Author)]
	}
}

func sortNewestFirst(releases []Release) {
	slices.SortStableFunc(releases, func(a, b Release) int {
		va, _ := parseVersion(a.Version)
		vb, _ := parseVersion(b.Version)
		return vb.compare(va)
	})
}

func cloneReleases(releases []Release) []Release {
	out := make([]Release, len(releases))
	for i, r := range releases {
		out[i] = r
		out[i].Entries = slices.Clone(r.Entries)
		if out[i].Entries == nil {
			out[i].Entries = []Entry{}
		}
	}
	return out
}
