package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/SyncYomi/SyncYomi/internal/changelog"
)

const (
	changelogFile = "CHANGELOG.md"
	botSuffix     = "[bot]"
)

type tag struct {
	Name string
	Date string
}

type archive interface {
	Tags() ([]tag, error)
	ReleaseNotes() (map[string]string, error)
	CommitsBetween(previous, name string) (string, error)
	Subjects(commits []string) (map[string]string, error)
	PullRequestAuthors() (map[int]account, error)
}

type gitArchive struct {
	dir        string
	repository string
}

func (g gitArchive) git(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", g.dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func (g gitArchive) Tags() ([]tag, error) {
	out, err := g.git("tag", "--list", "--format=%(refname:short)%09%(creatordate:short)")
	if err != nil {
		return nil, err
	}
	var tags []tag
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if name, date, ok := strings.Cut(line, "\t"); ok {
			tags = append(tags, tag{Name: name, Date: date})
		}
	}
	return tags, nil
}

func (g gitArchive) ReleaseNotes() (map[string]string, error) {
	out, err := runGH([]string{
		"api", "--paginate", "repos/" + g.repository + "/releases?per_page=100",
		"--jq", ".[] | select(.draft | not) | [.tag_name, .body // \"\"] | @json",
	})
	if err != nil {
		return nil, err
	}
	notes := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		var pair [2]string
		if err := json.Unmarshal([]byte(line), &pair); err != nil {
			return nil, fmt.Errorf("read release notes: %w", err)
		}
		notes[pair[0]] = pair[1]
	}
	return notes, nil
}

func (g gitArchive) CommitsBetween(previous, name string) (string, error) {
	revisions := name
	if previous != "" {
		revisions = previous + ".." + name
	}
	return g.git("log", "--no-merges", "--format=%h %s", revisions)
}

func (g gitArchive) Subjects(commits []string) (map[string]string, error) {
	subjects := map[string]string{}
	if len(commits) == 0 {
		return subjects, nil
	}
	out, err := g.git(append([]string{"log", "--no-walk", "--format=%H %s"}, commits...)...)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		sha, subject, _ := strings.Cut(line, " ")
		for _, short := range commits {
			if strings.HasPrefix(sha, short) {
				subjects[short] = subject
			}
		}
	}
	return subjects, nil
}

func (g gitArchive) PullRequestAuthors() (map[int]account, error) {
	out, err := runGH([]string{
		"api", "--paginate", "repos/" + g.repository + "/pulls?state=all&per_page=100",
		"--jq", ".[] | [.number, .user.login, .user.type] | @tsv",
	})
	if err != nil {
		return nil, err
	}
	authors := map[int]account{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\t")
		number, err := strconv.Atoi(fields[0])
		if err != nil || len(fields) != 3 {
			continue
		}
		authors[number] = account{Login: fields[1], Type: fields[2]}
	}
	return authors, nil
}

type historySource string

const (
	fromChangelog    historySource = "CHANGELOG.md"
	fromReleaseNotes historySource = "GitHub release notes"
	fromCommits      historySource = "commit subjects"
)

type sourcedRelease struct {
	changelog.HistoricRelease
	source historySource
}

func runBackfill(dir string, stdout, stderr io.Writer, d deps) int {
	if err := backfill(dir, stdout, stderr, d); err != nil {
		fmt.Fprintln(stderr, "changes:", err)
		return exitProblem
	}
	return exitOK
}

func backfill(dir string, stdout, stderr io.Writer, d deps) error {
	existing, err := readReleases(dir)
	if err != nil {
		return err
	}
	present := map[string]bool{}
	for _, release := range existing {
		present[release.Version] = true
	}

	old := d.archive(dir)
	missing, err := missingReleases(dir, present, old)
	if err != nil {
		return err
	}
	if err := (creditor{archive: old, accounts: d.accounts}).credit(missing); err != nil {
		return err
	}

	historic := make([]changelog.HistoricRelease, len(missing))
	counts := map[historySource]int{}
	for i, release := range missing {
		historic[i] = release.HistoricRelease
		counts[release.source]++
	}
	releases, warnings, err := changelog.Backfill(existing, historic)
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	entries := 0
	for _, release := range releases {
		if !present[release.Version] {
			entries += len(release.Entries)
		}
	}

	data, err := changelog.MarshalReleases(releases)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, releasesFile), data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "added %d releases with %d entries: %d from %s, %d from %s, %d from %s\n",
		len(missing), entries, counts[fromChangelog], fromChangelog,
		counts[fromReleaseNotes], fromReleaseNotes, counts[fromCommits], fromCommits)
	return nil
}

func missingReleases(dir string, present map[string]bool, old archive) ([]sourcedRelease, error) {
	markdown, err := os.ReadFile(filepath.Join(dir, changelogFile))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", changelogFile, err)
	}
	covered := maps.Clone(present)
	var missing []sourcedRelease
	for _, release := range changelog.ParseChangelogMarkdown(string(markdown)) {
		if !covered[release.Version] {
			missing = append(missing, sourcedRelease{HistoricRelease: release, source: fromChangelog})
		}
		covered[release.Version] = true
	}
	if err := useCommitTypes(missing, old); err != nil {
		return nil, err
	}

	tags, err := releaseTags(old)
	if err != nil {
		return nil, err
	}
	var notes map[string]string
	for i, released := range tags {
		version := strings.TrimPrefix(released.Name, "v")
		if covered[version] {
			continue
		}
		if notes == nil {
			if notes, err = old.ReleaseNotes(); err != nil {
				return nil, err
			}
		}
		release := sourcedRelease{source: fromReleaseNotes}
		release.Version, release.Date = version, released.Date
		release.Changes = changelog.ParseCommitSubjects(notes[released.Name])
		if len(release.Changes) == 0 {
			previous := ""
			if i > 0 {
				previous = tags[i-1].Name
			}
			commits, err := old.CommitsBetween(previous, released.Name)
			if err != nil {
				return nil, err
			}
			release.source = fromCommits
			release.Changes = changelog.ParseCommitSubjects(commits)
		}
		missing = append(missing, release)
	}
	return missing, nil
}

func releaseTags(old archive) ([]tag, error) {
	tags, err := old.Tags()
	if err != nil {
		return nil, err
	}
	tags = slices.DeleteFunc(slices.Clone(tags), func(t tag) bool {
		return !strings.HasPrefix(t.Name, "v") || changelog.CheckVersion(strings.TrimPrefix(t.Name, "v")) != nil ||
			changelog.CheckDate(t.Date) != nil
	})
	slices.SortFunc(tags, func(a, b tag) int {
		return changelog.CompareVersions(strings.TrimPrefix(a.Name, "v"), strings.TrimPrefix(b.Name, "v"))
	})
	return tags, nil
}

func useCommitTypes(releases []sourcedRelease, old archive) error {
	var commits []string
	for _, release := range releases {
		for _, change := range release.Changes {
			if change.Commit != "" {
				commits = append(commits, change.Commit)
			}
		}
	}
	if len(commits) == 0 {
		return nil
	}
	subjects, err := old.Subjects(commits)
	if err != nil {
		return err
	}
	for _, release := range releases {
		for i, change := range release.Changes {
			if subject, ok := subjects[change.Commit]; ok {
				release.Changes[i].Type = changelog.ParseSubject(subject).Type
			}
		}
	}
	return nil
}

type creditor struct {
	archive  archive
	accounts accountLookup
}

func (c creditor) credit(releases []sourcedRelease) error {
	var pullRequests map[int]account
	byCommit := map[string]account{}
	for _, release := range releases {
		for i := range release.Changes {
			change := &release.Changes[i]
			if change.PR > 0 && pullRequests == nil {
				var err error
				if pullRequests, err = c.archive.PullRequestAuthors(); err != nil {
					return err
				}
			}
			author, known := pullRequests[change.PR]
			if !known && change.Commit != "" {
				if author, known = byCommit[change.Commit]; !known {
					var err error
					if author, err = c.accounts.Account(change.Commit); err != nil {
						return fmt.Errorf("author of commit %s: %w", change.Commit, err)
					}
					byCommit[change.Commit] = author
				}
			}
			switch {
			case isBot(author):
				change.Type = changelog.TypeInternal
			case changelog.ValidLogin(author.Login):
				change.Author = author.Login
			}
		}
	}
	return nil
}

func isBot(a account) bool {
	return a.Type == botAccountType || strings.HasSuffix(a.Login, botSuffix)
}
