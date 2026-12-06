package changelog

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type HistoricChange struct {
	Type   ChangeType
	Text   string
	PR     int
	Commit string
	Author string
}

type HistoricRelease struct {
	Version string
	Date    string
	Changes []HistoricChange
}

var (
	releaseHeading  = regexp.MustCompile(`^## \[?v?(\d+\.\d+\.\d+)\]?(?:\([^)]*\))? \((\d{4}-\d{2}-\d{2})\)\s*$`)
	sectionHeading  = regexp.MustCompile(`^### (.+?)\s*$`)
	listItem        = regexp.MustCompile(`^[*-] (.+?)\s*$`)
	boldScope       = regexp.MustCompile(`^\*\*([^*]+):\*\* (.+)$`)
	commitLink      = regexp.MustCompile(` \(\[([0-9a-f]{7,40})\]\([^)]*\)\)$`)
	pullRequestLink = regexp.MustCompile(` \(\[#(\d+)\]\([^)]*\)\)$`)
	pullRequestRef  = regexp.MustCompile(` \(#(\d+)\)$`)
	commitLine      = regexp.MustCompile(`^(?:[*-] )?([0-9a-f]{7,40}) (.+?)\s*$`)
	conventional    = regexp.MustCompile(`^([A-Za-z]+)(?:\(([^)]*)\))?!?:\s*(.+)$`)
	markdownLink    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	address         = regexp.MustCompile(`\S+://\S+`)
	angleBrackets   = regexp.MustCompile(`<([^<>]*)>`)
	whitespace      = regexp.MustCompile(`\s+`)
)

const wordsThatNeedAScope = 2

var sectionTypes = map[string]ChangeType{
	"New Features":             TypeFeature,
	"Features":                 TypeFeature,
	"Bug Fixes":                TypeFix,
	"Performance Improvements": TypeFix,
	"Documentation":            TypeDocs,
}

var conventionalTypes = map[string]ChangeType{
	"feat": TypeFeature,
	"fix":  TypeFix,
	"perf": TypeFix,
	"docs": TypeDocs,
}

var plumbingScopes = map[string]bool{
	"ci": true, "e2e": true, "deps": true, "deps-dev": true, "test": true, "tests": true,
	"release": true, "workflow": true, "workflows": true,
}

func ParseChangelogMarkdown(markdown string) []HistoricRelease {
	var releases []HistoricRelease
	sectionType := TypeInternal
	for _, line := range strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n") {
		if match := releaseHeading.FindStringSubmatch(line); match != nil {
			releases = append(releases, HistoricRelease{Version: match[1], Date: match[2]})
			sectionType = TypeInternal
			continue
		}
		if len(releases) == 0 {
			continue
		}
		if match := sectionHeading.FindStringSubmatch(line); match != nil {
			sectionType = TypeInternal
			if known, ok := sectionTypes[match[1]]; ok {
				sectionType = known
			}
			continue
		}
		match := listItem.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		if change, ok := changelogItem(match[1], sectionType); ok {
			release := &releases[len(releases)-1]
			release.Changes = append(release.Changes, change)
		}
	}
	return releases
}

func changelogItem(item string, sectionType ChangeType) (HistoricChange, bool) {
	change := HistoricChange{Type: sectionType}
	if match := commitLink.FindStringSubmatch(item); match != nil {
		change.Commit = match[1]
		item = strings.TrimSuffix(item, match[0])
	}
	for {
		match := pullRequestLink.FindStringSubmatch(item)
		if match == nil {
			break
		}
		if change.PR == 0 {
			change.PR = atoi(match[1])
		}
		item = strings.TrimSuffix(item, match[0])
	}
	if match := boldScope.FindStringSubmatch(item); match != nil {
		item = withNeededScope(match[1], match[2])
		if plumbingScopes[strings.ToLower(match[1])] {
			change.Type = TypeInternal
		}
	}
	change.Text = cleanText(item)
	return change, change.Text != ""
}

func ParseCommitSubjects(lines string) []HistoricChange {
	var changes []HistoricChange
	for _, line := range strings.Split(strings.ReplaceAll(lines, "\r\n", "\n"), "\n") {
		match := commitLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		change := ParseSubject(match[2])
		change.Commit = match[1]
		if change.Text != "" {
			changes = append(changes, change)
		}
	}
	return changes
}

func ParseSubject(subject string) HistoricChange {
	subject = strings.TrimSpace(subject)
	change := HistoricChange{Type: TypeInternal}
	for {
		match := pullRequestRef.FindStringSubmatch(subject)
		if match == nil {
			break
		}
		if change.PR == 0 {
			change.PR = atoi(match[1])
		}
		subject = strings.TrimSuffix(subject, match[0])
	}
	if match := conventional.FindStringSubmatch(subject); match != nil {
		subject = withNeededScope(match[2], match[3])
		if known, ok := conventionalTypes[strings.ToLower(match[1])]; ok && !plumbingScopes[strings.ToLower(match[2])] {
			change.Type = known
		}
	}
	change.Text = cleanText(subject)
	return change
}

func withNeededScope(scope, subject string) string {
	saysLittle := len(strings.Fields(subject)) <= wordsThatNeedAScope
	if scope == "" || !saysLittle || strings.Contains(strings.ToLower(subject), strings.ToLower(scope)) {
		return subject
	}
	return scope + ": " + subject
}

func atoi(digits string) int {
	number, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return number
}

func cleanText(text string) string {
	text = markdownLink.ReplaceAllString(text, "$1")
	text = address.ReplaceAllString(text, "")
	text = angleBrackets.ReplaceAllString(text, "$1")
	text = strings.ReplaceAll(text, "```", "")
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '@' || r == '<':
			return -1
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return ' '
		}
		return r
	}, text)
	text = strings.TrimLeft(text, "#>|-*+ \t")
	text = strings.TrimRight(whitespace.ReplaceAllString(text, " "), " .")
	if text == "" {
		return ""
	}
	if utf8.RuneCountInString(text) >= MaxTextLength {
		text = strings.TrimRight(string([]rune(text)[:MaxTextLength-2]), " ") + "…"
	}
	first, size := utf8.DecodeRuneInString(text)
	text = string(unicode.ToUpper(first)) + text[size:]
	if strings.HasSuffix(text, "!") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, "…") {
		return text
	}
	return text + "."
}

func Backfill(existing []Release, historic []HistoricRelease) ([]Release, []string, error) {
	releases := cloneReleases(existing)
	kept := len(releases)
	for _, old := range historic {
		if slices.ContainsFunc(releases, func(r Release) bool { return r.Version == old.Version }) {
			continue
		}
		release := Release{Version: old.Version, Date: old.Date, Entries: []Entry{}}
		for _, change := range old.Changes {
			entry := Entry{Type: change.Type, Text: change.Text, Author: change.Author, PR: change.PR}
			if !slices.ContainsFunc(release.Entries, func(e Entry) bool { return sameEntry(e, entry) }) {
				release.Entries = append(release.Entries, entry)
			}
		}
		slices.SortStableFunc(release.Entries, compareEntries)
		releases = append(releases, release)
	}

	if err := validateUnordered(releases); err != nil {
		return nil, nil, err
	}
	added := releases[kept:]
	warnings := markEarliestContributions(releases, func(r *Release) bool {
		return slices.ContainsFunc(added, func(a Release) bool { return a.Version == r.Version })
	})
	sortNewestFirst(releases)
	if err := validateReleases(releases); err != nil {
		return nil, nil, err
	}
	return releases, warnings, nil
}

func validateUnordered(releases []Release) error {
	for _, release := range releases {
		if err := validateReleases([]Release{release}); err != nil {
			return err
		}
	}
	return nil
}

func markEarliestContributions(releases []Release, writable func(*Release) bool) []string {
	oldestFirst := make([]*Release, len(releases))
	for i := range releases {
		oldestFirst[i] = &releases[i]
	}
	slices.SortStableFunc(oldestFirst, func(a, b *Release) int {
		va, _ := parseVersion(a.Version)
		vb, _ := parseVersion(b.Version)
		return va.compare(vb)
	})

	var warnings []string
	seen := map[string]bool{}
	for _, release := range oldestFirst {
		earliest := earliestEntryByAuthor(release.Entries, seen)
		for i := range release.Entries {
			entry := &release.Entries[i]
			key := strings.ToLower(entry.Author)
			first := entry.Author != "" && earliest[key] == i && !seen[key]
			switch {
			case writable(release):
				entry.FirstContribution = first
			case entry.FirstContribution != first:
				warnings = append(warnings, fmt.Sprintf(
					"release %s: entry %q by %s has first_contribution %t, the full history says %t; left as it is",
					release.Version, entry.Text, entry.Author, entry.FirstContribution, first))
			}
		}
		for _, entry := range release.Entries {
			seen[strings.ToLower(entry.Author)] = true
		}
	}
	return warnings
}

func earliestEntryByAuthor(entries []Entry, seen map[string]bool) map[string]int {
	earliest := map[string]int{}
	for i, entry := range entries {
		key := strings.ToLower(entry.Author)
		if entry.Author == "" || seen[key] {
			continue
		}
		current, found := earliest[key]
		if !found || (entry.PR > 0 && (entries[current].PR == 0 || entry.PR < entries[current].PR)) {
			earliest[key] = i
		}
	}
	return earliest
}
