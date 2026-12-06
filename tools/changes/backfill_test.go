package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/changelog"
)

const compiledReleases = `[
  {
    "version": "1.8.0",
    "date": "2026-12-02",
    "entries": [
      {
        "type": "feature",
        "text": "Sign in with a passkey.",
        "author": "kaiserbh",
        "pr": 348,
        "first_contribution": false
      }
    ]
  }
]
`

const oldChangelog = `# Changelog

## [1.8.0](https://github.com/syncyomi/syncyomi/compare/v1.2.0...v1.8.0) (2026-12-02)


### New Features

* **auth:** sign in with passkeys ([#348](https://github.com/syncyomi/syncyomi/issues/348)) ([2e588cd](https://github.com/syncyomi/syncyomi/commit/2e588cd88a37d4e254aca54850b14e967aa7df2b))

## [1.2.0](https://github.com/syncyomi/syncyomi/compare/v1.1.0...v1.2.0) (2026-08-29)


### New Features

* **sync:** keep sync history ([#202](https://github.com/syncyomi/syncyomi/issues/202)) ([e8e82b1](https://github.com/syncyomi/syncyomi/commit/e8e82b13709f204ec569c2ef7390913d1f42d277))


### Bug Fixes

* **web:** migrate the Tailwind config ([f2f20a9](https://github.com/syncyomi/syncyomi/commit/f2f20a93293d4eca7fbb574d1ae4c03bb1a37663))
* **docker:** fix a build bumped by a bot ([#205](https://github.com/syncyomi/syncyomi/issues/205)) ([3e500c9](https://github.com/syncyomi/syncyomi/commit/3e500c938d0fdb17e032ef3ada359681670ca1a5))


### Other Changes

* **sync:** render the backup on demand ([#360](https://github.com/syncyomi/syncyomi/issues/360)) ([910bc5c](https://github.com/syncyomi/syncyomi/commit/910bc5c1de11f743c1aa05ea64782e7bb336bed3))
* drop master from the release workflow ([#188](https://github.com/syncyomi/syncyomi/issues/188)) ([a834ac0](https://github.com/syncyomi/syncyomi/commit/a834ac0b5da5693d2830ee16dcfe78bd3e587def))


### Dependencies

* bump vue from 3.5.39 to 3.5.40 in /web ([#166](https://github.com/syncyomi/syncyomi/issues/166)) ([9ad51bd](https://github.com/syncyomi/syncyomi/commit/9ad51bd0a0e62f1e077424402882641efd2a134d))
`

const goreleaserNotes = `## Changelog
### New Features
* 273fa15 feat(sync): store device id. (#37)
### Bug Fixes
* e6574cf fix(sync): GetSyncData panic
### Other work
* f1d5ae3 Update README.md

**Full Changelog**: https://github.com/SyncYomi/SyncYomi/compare/v0.3.8...v1.0.0
`

type stubArchive struct {
	tags     []tag
	notes    map[string]string
	commits  map[string]string
	subjects map[string]string
	authors  map[int]account
	err      error
	ranges   []string
}

func (s *stubArchive) Tags() ([]tag, error) { return s.tags, s.err }

func (s *stubArchive) ReleaseNotes() (map[string]string, error) { return s.notes, s.err }

func (s *stubArchive) CommitsBetween(previous, name string) (string, error) {
	s.ranges = append(s.ranges, previous+".."+name)
	return s.commits[name], s.err
}

func (s *stubArchive) Subjects([]string) (map[string]string, error) { return s.subjects, s.err }

func (s *stubArchive) PullRequestAuthors() (map[int]account, error) { return s.authors, s.err }

func oldProject(t *testing.T) (*repo, *stubArchive, *stubLogins) {
	t.Helper()
	r := newRepo(t)
	r.write(releasesFile, compiledReleases)
	r.write("CHANGELOG.md", oldChangelog)
	old := &stubArchive{
		tags: []tag{
			{"v0.1.0", "2023-04-14"}, {"v1.0.0", "2024-04-10"}, {"v1.2.0", "2026-08-30"}, {"v1.8.0", "2026-12-02"},
			{"nightly", "2026-12-05"},
		},
		notes:    map[string]string{"v1.0.0": goreleaserNotes, "v1.2.0": "ignored, the changelog wins"},
		commits:  map[string]string{"v0.1.0": "16feb8a feat: added ci and docker images.\nbef312d fix: router guard logic.\n"},
		subjects: map[string]string{"910bc5c": "perf(sync): render the backup on demand (#360)"},
		authors: map[int]account{
			37:  {Login: "kaiserbh", Type: "User"},
			166: {Login: "dependabot[bot]", Type: "Bot"},
			188: {Login: "kaiserbh", Type: "User"},
			202: {Login: "newcomer", Type: "User"},
			205: {Login: "renovate", Type: "Bot"},
			360: {Login: "kaiserbh", Type: "User"},
		},
	}
	logins := &stubLogins{
		bySHA: map[string]string{"f2f20a9": "kaiserbh", "e6574cf": "kaiserbh", "f1d5ae3": "github-actions[bot]", "16feb8a": "kaiserbh"},
		types: map[string]string{"f1d5ae3": "Bot"},
	}
	return r, old, logins
}

func entriesOf(t *testing.T, r *repo, version string) []changelog.Entry {
	t.Helper()
	for _, release := range releases(t, r) {
		if release.Version == version {
			return release.Entries
		}
	}
	t.Fatalf("no release %s", version)
	return nil
}

func TestBackfill_WritesOlderReleasesBelowTheCompiledOnes(t *testing.T) {
	r, old, logins := oldProject(t)

	res := r.runWith(logins, old, "backfill")

	if res.code != exitOK {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	written := r.read(releasesFile)
	if kept := strings.TrimSuffix(compiledReleases, "\n]\n"); !strings.HasPrefix(written, kept+",\n") {
		t.Errorf("the compiled release is not byte-identical at the top:\n%s", written)
	}
	var order []string
	for _, release := range releases(t, r) {
		order = append(order, release.Version+" "+release.Date)
	}
	want := []string{"1.8.0 2026-12-02", "1.2.0 2026-08-29", "1.0.0 2024-04-10", "0.1.0 2023-04-14"}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("releases: got %v, want %v", order, want)
	}
	if !strings.Contains(res.stdout, "3 releases") {
		t.Errorf("stdout does not count the added releases: %q", res.stdout)
	}
}

func TestBackfill_TakesAChangelogSectionWithItsTypesAndAuthors(t *testing.T) {
	r, old, logins := oldProject(t)

	r.runWith(logins, old, "backfill")

	want := []changelog.Entry{
		{Type: changelog.TypeFeature, Text: "Keep sync history.", Author: "newcomer", PR: 202, FirstContribution: true},
		{Type: changelog.TypeFix, Text: "Migrate the Tailwind config.", Author: "kaiserbh"},
		{Type: changelog.TypeFix, Text: "Render the backup on demand.", Author: "kaiserbh", PR: 360},
		{Type: changelog.TypeInternal, Text: "Bump vue from 3.5.39 to 3.5.40 in /web.", PR: 166},
		{Type: changelog.TypeInternal, Text: "Drop master from the release workflow.", Author: "kaiserbh", PR: 188},
		{Type: changelog.TypeInternal, Text: "Fix a build bumped by a bot.", PR: 205},
	}
	if got := entriesOf(t, r, "1.2.0"); !reflect.DeepEqual(got, want) {
		t.Errorf("entries:\ngot  %+v\nwant %+v", got, want)
	}
}

func TestBackfill_UsesReleaseNotesForATagMissingFromTheChangelog(t *testing.T) {
	r, old, logins := oldProject(t)

	r.runWith(logins, old, "backfill")

	want := []changelog.Entry{
		{Type: changelog.TypeFeature, Text: "Store device id.", Author: "kaiserbh", PR: 37},
		{Type: changelog.TypeFix, Text: "GetSyncData panic.", Author: "kaiserbh"},
		{Type: changelog.TypeInternal, Text: "Update README.md."},
	}
	if got := entriesOf(t, r, "1.0.0"); !reflect.DeepEqual(got, want) {
		t.Errorf("entries:\ngot  %+v\nwant %+v", got, want)
	}
}

func TestBackfill_UsesCommitSubjectsForATagWithoutReleaseNotes(t *testing.T) {
	r, old, logins := oldProject(t)

	r.runWith(logins, old, "backfill")

	want := []changelog.Entry{
		{Type: changelog.TypeFeature, Text: "Added ci and docker images.", Author: "kaiserbh", FirstContribution: true},
		{Type: changelog.TypeFix, Text: "Router guard logic."},
	}
	if got := entriesOf(t, r, "0.1.0"); !reflect.DeepEqual(got, want) {
		t.Errorf("entries:\ngot  %+v\nwant %+v", got, want)
	}
	if want := []string{"..v0.1.0"}; !reflect.DeepEqual(old.ranges, want) {
		t.Errorf("commit ranges asked: got %v, want %v", old.ranges, want)
	}
}

func TestBackfill_RunTwiceGivesTheSameFileWithoutAskingAgain(t *testing.T) {
	r, old, logins := oldProject(t)
	r.runWith(logins, old, "backfill")
	once := r.read(releasesFile)
	asked := len(logins.asked)

	res := r.runWith(logins, old, "backfill")

	if res.code != exitOK {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if twice := r.read(releasesFile); twice != once {
		t.Errorf("the second run changed the file:\n%s", twice)
	}
	if len(logins.asked) != asked {
		t.Errorf("the second run looked up %d more accounts, want none", len(logins.asked)-asked)
	}
}

func TestBackfill_ChangesNothingWhenALookupFails(t *testing.T) {
	tests := []struct {
		name string
		fail func(*stubArchive, *stubLogins)
	}{
		{"the archive", func(old *stubArchive, _ *stubLogins) { old.err = errors.New("gh is not installed") }},
		{"a commit author", func(_ *stubArchive, logins *stubLogins) { logins.err = errors.New("rate limited") }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, old, logins := oldProject(t)
			tc.fail(old, logins)

			res := r.runWith(logins, old, "backfill")

			if res.code != exitProblem || res.stderr == "" {
				t.Errorf("exit %d, stderr %q; want a reported problem", res.code, res.stderr)
			}
			if r.read(releasesFile) != compiledReleases {
				t.Error("the releases file changed")
			}
		})
	}
}

func TestBackfill_SaysWhenACompiledFlagDisagreesWithTheHistory(t *testing.T) {
	r, old, logins := oldProject(t)
	r.write(releasesFile, strings.Replace(compiledReleases, `"author": "kaiserbh"`, `"author": "stranger"`, 1))

	res := r.runWith(logins, old, "backfill")

	if res.code != exitOK || !strings.Contains(res.stderr, "stranger") {
		t.Errorf("exit %d, stderr %q; want a warning about stranger", res.code, res.stderr)
	}
}
