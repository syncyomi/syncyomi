package changelog

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"
)

func historic(version, date string, changes ...HistoricChange) HistoricRelease {
	return HistoricRelease{Version: version, Date: date, Changes: changes}
}

func TestParseChangelogMarkdown_ReadsEachReleaseWithTypesAndCleanText(t *testing.T) {
	markdown, err := os.ReadFile("testdata/CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}

	got := ParseChangelogMarkdown(string(markdown))

	want := []HistoricRelease{
		historic("1.2.0", "2026-08-29",
			HistoricChange{Type: TypeFeature, Text: "Keep sync history and track devices per api key.", PR: 202, Commit: "e8e82b1"},
			HistoricChange{Type: TypeFix, Text: "Login issue over non https.", PR: 153, Commit: "2c05671"},
			HistoricChange{Type: TypeFix, Text: "Migrate PostCSS/Tailwind config for v4.", Commit: "f2f20a9"},
			HistoricChange{Type: TypeInternal, Text: "Retry a repeatable adb command.", PR: 367, Commit: "e523c65"},
			HistoricChange{Type: TypeInternal, Text: "Drop master from release workflow triggers.", PR: 188, Commit: "a834ac0"},
			HistoricChange{Type: TypeDocs, Text: "Add architecture, api, operations and development guides.", PR: 203, Commit: "2b0b55f"},
			HistoricChange{Type: TypeInternal, Text: "Add e2e frontend test.", PR: 154, Commit: "2ae1466"},
			HistoricChange{Type: TypeInternal, Text: "Bump tanstack/vue-query in /web in the npm-minor-patch group.", PR: 198, Commit: "1e95a66"},
		),
		historic("1.1.0", "2026-07-10",
			HistoricChange{Type: TypeFix, Text: "Store sync timestamps in UTC.", PR: 211, Commit: "7cd9f18"},
			HistoricChange{Type: TypeFix, Text: "Build: lockfile mismatch.", PR: 143, Commit: "27dc7f8"},
		),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("releases:\ngot  %+v\nwant %+v", got, want)
	}
}

func TestParseCommitSubjects_MapsConventionalTypesAndCleansTheText(t *testing.T) {
	tests := []struct {
		name string
		line string
		want HistoricChange
	}{
		{"feat is a feature", "* 5e2ed84 feat(notification): add ntfy service provider support (#68)",
			HistoricChange{Type: TypeFeature, Text: "Add ntfy service provider support.", PR: 68, Commit: "5e2ed84"}},
		{"fix is a fix", "* e6574cf fix(sync): GetSyncData panic",
			HistoricChange{Type: TypeFix, Text: "GetSyncData panic.", Commit: "e6574cf"}},
		{"perf is a fix", "* 910bc5c perf(sync): render the backup on demand (#360)",
			HistoricChange{Type: TypeFix, Text: "Render the backup on demand.", PR: 360, Commit: "910bc5c"}},
		{"docs is docs", "* 4afe78c docs: explain the config file",
			HistoricChange{Type: TypeDocs, Text: "Explain the config file.", Commit: "4afe78c"}},
		{"chore is internal", "* 4afe78b chore: update README.md (#57)",
			HistoricChange{Type: TypeInternal, Text: "Update README.md.", PR: 57, Commit: "4afe78b"}},
		{"a breaking marker is dropped", "* 1a2b3c4 feat(api)!: drop the v0 routes (#70)",
			HistoricChange{Type: TypeFeature, Text: "Drop the v0 routes.", PR: 70, Commit: "1a2b3c4"}},
		{"a test-plumbing scope is internal", "* 1a2b3c5 fix(ci): pin the runner image",
			HistoricChange{Type: TypeInternal, Text: "Pin the runner image.", Commit: "1a2b3c5"}},
		{"a subject without a type is internal", "* f1d5ae3 Update README.md",
			HistoricChange{Type: TypeInternal, Text: "Update README.md.", Commit: "f1d5ae3"}},
		{"a scope stays when two words say too little", "* 81ae53f feat(settings): added tabs.",
			HistoricChange{Type: TypeFeature, Text: "Settings: added tabs.", Commit: "81ae53f"}},
		{"a scope the words already name is dropped", "* 81ae53e chore(auth): remove auth.",
			HistoricChange{Type: TypeInternal, Text: "Remove auth.", Commit: "81ae53e"}},
		{"a plain git log line works too", "bef312d fix: router guard logic.",
			HistoricChange{Type: TypeFix, Text: "Router guard logic.", Commit: "bef312d"}},
		{"mentions and links are removed", "* 1a2b3c6 fix: thank @someone, see https://example.com/x for <details>",
			HistoricChange{Type: TypeFix, Text: "Thank someone, see for details.", Commit: "1a2b3c6"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseCommitSubjects("## Changelog\n### Section\n" + tc.line + "\n\n**Full Changelog**: https://example.com\n")

			if !reflect.DeepEqual(got, []HistoricChange{tc.want}) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func compiledHistory() []Release {
	return []Release{
		{Version: "1.8.1", Date: "2026-12-03", Entries: []Entry{{Type: TypeFix, Text: "A fix.", Author: "kaiserbh", PR: 376}}},
		{Version: "1.8.0", Date: "2026-12-02", Entries: []Entry{{Type: TypeFeature, Text: "A feature.", Author: "Lolle2000la", PR: 340}}},
	}
}

func TestBackfill_AddsOlderReleasesBelowTheExistingOnesNewestFirst(t *testing.T) {
	existing := compiledHistory()
	before := mustMarshal(t, existing)

	got, _, err := Backfill(existing, []HistoricRelease{
		historic("0.1.0", "2023-04-14", HistoricChange{Type: TypeFeature, Text: "First.", Author: "kaiserbh"}),
		historic("1.7.4", "2026-10-29", HistoricChange{Type: TypeFix, Text: "Later.", Author: "Lolle2000la", PR: 312}),
		historic("1.0.0", "2024-04-10", HistoricChange{Type: TypeInternal, Text: "Middle."}),
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"1.8.1", "1.8.0", "1.7.4", "1.0.0", "0.1.0"}; !reflect.DeepEqual(versions(got), want) {
		t.Errorf("versions: got %v, want %v", versions(got), want)
	}
	after := mustMarshal(t, got)
	if kept := bytes.TrimSuffix(before, []byte("\n]\n")); !bytes.HasPrefix(after, kept) {
		t.Errorf("the existing releases changed:\n%s", after)
	}
}

func TestBackfill_NeverReplacesAReleaseThatIsAlreadyThere(t *testing.T) {
	existing := compiledHistory()

	got, _, err := Backfill(existing, []HistoricRelease{
		historic("1.8.0", "2020-01-01", HistoricChange{Type: TypeFix, Text: "Rewritten."}),
	})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, existing) {
		t.Errorf("got %+v, want the existing history", got)
	}
}

func TestBackfill_RunTwiceGivesTheSameHistory(t *testing.T) {
	old := []HistoricRelease{
		historic("1.7.4", "2026-10-29",
			HistoricChange{Type: TypeFix, Text: "Later.", Author: "someone", PR: 312},
			HistoricChange{Type: TypeFeature, Text: "Feature.", Author: "kaiserbh", PR: 313}),
		historic("0.1.0", "2023-04-14", HistoricChange{Type: TypeFeature, Text: "First.", Author: "kaiserbh"}),
	}
	once, _, err := Backfill(compiledHistory(), old)
	if err != nil {
		t.Fatal(err)
	}

	twice, _, err := Backfill(once, old)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(mustMarshal(t, once), mustMarshal(t, twice)) {
		t.Errorf("second run changed the history:\n%s", mustMarshal(t, twice))
	}
}

func TestBackfill_OrdersAndDeduplicatesEntriesLikeCompile(t *testing.T) {
	got, _, err := Backfill(nil, []HistoricRelease{
		historic("1.0.0", "2024-04-10",
			HistoricChange{Type: TypeInternal, Text: "Chore.", PR: 9},
			HistoricChange{Type: TypeFix, Text: "Fix.", PR: 8},
			HistoricChange{Type: TypeFeature, Text: "Feature.", PR: 7},
			HistoricChange{Type: TypeFix, Text: "Fix.", PR: 8}),
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []Entry{
		{Type: TypeFeature, Text: "Feature.", PR: 7},
		{Type: TypeFix, Text: "Fix.", PR: 8},
		{Type: TypeInternal, Text: "Chore.", PR: 9},
	}
	if !reflect.DeepEqual(got[0].Entries, want) {
		t.Errorf("entries: got %+v, want %+v", got[0].Entries, want)
	}
}

func TestBackfill_MarksTheEarliestEntryOfEachPerson(t *testing.T) {
	got, _, err := Backfill(nil, []HistoricRelease{
		historic("1.1.0", "2024-04-22",
			HistoricChange{Type: TypeFix, Text: "Again.", Author: "KaiserBh", PR: 40},
			HistoricChange{Type: TypeFix, Text: "Newcomer.", Author: "someone", PR: 41}),
		historic("1.0.0", "2024-04-10",
			HistoricChange{Type: TypeFeature, Text: "Second.", Author: "kaiserbh", PR: 38},
			HistoricChange{Type: TypeFix, Text: "First.", Author: "kaiserbh", PR: 37},
			HistoricChange{Type: TypeInternal, Text: "Nobody."}),
	})
	if err != nil {
		t.Fatal(err)
	}

	first := map[string]bool{}
	for _, release := range got {
		for _, entry := range release.Entries {
			first[entry.Text] = entry.FirstContribution
		}
	}
	want := map[string]bool{"Again.": false, "Newcomer.": true, "Second.": false, "First.": true, "Nobody.": false}
	if !reflect.DeepEqual(first, want) {
		t.Errorf("first contributions: got %v, want %v", first, want)
	}
}

func TestBackfill_WarnsWhenAKeptFlagDisagreesWithTheFullHistory(t *testing.T) {
	existing := compiledHistory()

	got, warnings, err := Backfill(existing, []HistoricRelease{
		historic("1.0.0", "2024-04-10", HistoricChange{Type: TypeFeature, Text: "First.", Author: "kaiserbh"}),
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(warnings) != 1 || !strings.Contains(warnings[0], "Lolle2000la") || !strings.Contains(warnings[0], "1.8.0") {
		t.Errorf("warnings: got %q, want one about Lolle2000la in 1.8.0", warnings)
	}
	if got[1].Entries[0].FirstContribution {
		t.Error("the kept release was changed")
	}
}

func TestBackfill_RejectsTextTheHistoryCannotHold(t *testing.T) {
	_, _, err := Backfill(nil, []HistoricRelease{
		historic("1.0.0", "2024-04-10", HistoricChange{Type: TypeFix, Text: "thanks @x"}),
	})

	if err == nil {
		t.Error("got no error, want one")
	}
}
