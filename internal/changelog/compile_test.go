package changelog

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func versions(releases []Release) []string {
	out := make([]string, len(releases))
	for i, r := range releases {
		out[i] = r.Version
	}
	return out
}

func findRelease(t *testing.T, releases []Release, version string) Release {
	t.Helper()
	for _, r := range releases {
		if r.Version == version {
			return r
		}
	}
	t.Fatalf("release %s not found in %v", version, versions(releases))
	return Release{}
}

func pending(changeType ChangeType, text, author string, pr int) Pending {
	return Pending{Change: Change{Type: changeType, Text: text, Author: author}, PR: pr}
}

func TestCompile_CreatesTheReleaseWithItsEntries(t *testing.T) {
	got, err := Compile(
		[]Pending{pending(TypeFeature, "Passkeys.", "alice", 12), pending(TypeFix, "A fix.", "", 0)},
		nil, "1.9.0", "2026-12-10",
	)
	if err != nil {
		t.Fatal(err)
	}

	want := []Release{{
		Version: "1.9.0",
		Date:    "2026-12-10",
		Entries: []Entry{
			{Type: TypeFeature, Text: "Passkeys.", Author: "alice", PR: 12, FirstContribution: true},
			{Type: TypeFix, Text: "A fix."},
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("releases:\ngot  %+v\nwant %+v", got, want)
	}
}

func TestCompile_PutsTheNewestReleaseFirstBySemanticVersion(t *testing.T) {
	existing := []Release{
		{Version: "1.10.0", Date: "2026-12-01", Entries: []Entry{}},
		{Version: "1.2.0", Date: "2026-11-01", Entries: []Entry{}},
	}

	tests := []struct {
		version string
		want    []string
	}{
		{"1.11.0", []string{"1.11.0", "1.10.0", "1.2.0"}},
		{"1.9.0", []string{"1.10.0", "1.9.0", "1.2.0"}},
		{"1.1.0", []string{"1.10.0", "1.2.0", "1.1.0"}},
	}
	for _, tc := range tests {
		t.Run(tc.version, func(t *testing.T) {
			got, err := Compile([]Pending{pending(TypeFix, "x", "", 0)}, existing, tc.version, "2026-12-10")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(versions(got), tc.want) {
				t.Errorf("order: got %v, want %v", versions(got), tc.want)
			}
		})
	}
}

func TestCompile_MergesIntoAnExistingVersionInsteadOfDuplicatingIt(t *testing.T) {
	first, err := Compile([]Pending{pending(TypeFeature, "One.", "alice", 1)}, nil, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	got, err := Compile([]Pending{pending(TypeFix, "Two.", "bob", 2)}, first, "1.9.0", "2026-12-11")
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 {
		t.Fatalf("got %d releases, want 1: %v", len(got), versions(got))
	}
	release := got[0]
	if release.Date != "2026-12-11" {
		t.Errorf("date: got %s, want 2026-12-11", release.Date)
	}
	wantTexts := []string{"One.", "Two."}
	var gotTexts []string
	for _, e := range release.Entries {
		gotTexts = append(gotTexts, e.Text)
	}
	if !slices.Equal(gotTexts, wantTexts) {
		t.Errorf("entries: got %v, want %v", gotTexts, wantTexts)
	}
}

func TestCompile_CompilingTheSameChangeTwiceAddsItOnce(t *testing.T) {
	change := []Pending{pending(TypeFeature, "One.", "alice", 1)}
	first, err := Compile(change, nil, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	got, err := Compile(change, first, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, first) {
		t.Errorf("releases:\ngot  %+v\nwant %+v", got, first)
	}
}

func TestCompile_MarksAFirstContribution(t *testing.T) {
	existing := []Release{
		{Version: "1.8.0", Date: "2026-12-01", Entries: []Entry{{Type: TypeFix, Text: "Old.", Author: "Veteran", PR: 1}}},
	}

	tests := []struct {
		name    string
		pending []Pending
		want    []bool
	}{
		{"an author seen in an earlier release", []Pending{pending(TypeFix, "a", "Veteran", 5)}, []bool{false}},
		{"the earlier author in another letter case", []Pending{pending(TypeFix, "a", "vETERAN", 5)}, []bool{false}},
		{"an author seen nowhere", []Pending{pending(TypeFix, "a", "newbie", 5)}, []bool{true}},
		{"a second entry by the same new author", []Pending{pending(TypeFix, "a", "newbie", 5), pending(TypeDocs, "b", "Newbie", 6)}, []bool{true, true}},
		{"an unknown author", []Pending{pending(TypeFix, "a", "", 5)}, []bool{false}},
		{"a new author next to a veteran", []Pending{pending(TypeFix, "a", "newbie", 5), pending(TypeFix, "b", "Veteran", 6)}, []bool{true, false}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Compile(tc.pending, existing, "1.9.0", "2026-12-10")
			if err != nil {
				t.Fatal(err)
			}

			var flags []bool
			for _, e := range findRelease(t, got, "1.9.0").Entries {
				flags = append(flags, e.FirstContribution)
			}
			if !slices.Equal(flags, tc.want) {
				t.Errorf("first_contribution: got %v, want %v", flags, tc.want)
			}
		})
	}
}

func TestCompile_KeepsAFirstContributionWhenTheSameReleaseIsRebuilt(t *testing.T) {
	first, err := Compile([]Pending{pending(TypeFix, "a", "newbie", 5)}, nil, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	got, err := Compile([]Pending{pending(TypeFix, "b", "newbie", 6)}, first, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range got[0].Entries {
		if !e.FirstContribution {
			t.Errorf("entry %q lost first_contribution", e.Text)
		}
	}
}

func TestCompile_IgnoresAuthorsOfNewerReleasesForFirstContribution(t *testing.T) {
	existing := []Release{
		{Version: "2.0.0", Date: "2027-01-01", Entries: []Entry{{Type: TypeFix, Text: "Later.", Author: "newbie", PR: 9}}},
	}

	got, err := Compile([]Pending{pending(TypeFix, "a", "newbie", 5)}, existing, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	if !findRelease(t, got, "1.9.0").Entries[0].FirstContribution {
		t.Error("an author who only appears in a newer release is still first-time in the older one")
	}
}

func TestCompile_DoesNotModifyItsInput(t *testing.T) {
	existing := []Release{{Version: "1.9.0", Date: "2026-12-10", Entries: []Entry{{Type: TypeFix, Text: "One.", Author: "alice", PR: 1}}}}
	snapshot := slices.Clone(existing[0].Entries)

	_, err := Compile([]Pending{pending(TypeFix, "Two.", "bob", 2)}, existing, "1.9.0", "2026-12-11")
	if err != nil {
		t.Fatal(err)
	}

	if len(existing) != 1 || existing[0].Date != "2026-12-10" || !slices.Equal(existing[0].Entries, snapshot) {
		t.Errorf("existing releases were modified: %+v", existing)
	}
}

func TestCompile_RejectsABadVersionOrDate(t *testing.T) {
	tests := []struct{ name, version, date string }{
		{"empty version", "", "2026-12-10"},
		{"v prefix", "v1.9.0", "2026-12-10"},
		{"two parts", "1.9", "2026-12-10"},
		{"pre-release", "1.9.0-rc1", "2026-12-10"},
		{"bad date", "1.9.0", "10/12/2026"},
		{"empty date", "1.9.0", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Compile([]Pending{pending(TypeFix, "x", "", 0)}, nil, tc.version, tc.date); err == nil {
				t.Error("got no error, want one")
			}
		})
	}
}

func TestCompile_AnEntryIsTheSameWhateverItsAuthor(t *testing.T) {
	first, err := Compile([]Pending{pending(TypeFix, "One.", "", 7)}, nil, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	got, err := Compile([]Pending{pending(TypeFix, "One.", "alice", 7)}, first, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	if len(got[0].Entries) != 1 {
		t.Errorf("got %d entries, want 1: %+v", len(got[0].Entries), got[0].Entries)
	}
}

func TestCompile_OrdersEntriesByTypeThenPullRequestThenText(t *testing.T) {
	got, err := Compile([]Pending{
		pending(TypeInternal, "i", "", 1),
		pending(TypeDocs, "d", "", 2),
		pending(TypeFix, "f9", "", 9),
		pending(TypeFeature, "b", "", 5),
		pending(TypeFeature, "a", "", 5),
		pending(TypeFeature, "c", "", 3),
		pending(TypeFix, "f2", "", 2),
	}, nil, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	var texts []string
	for _, e := range got[0].Entries {
		texts = append(texts, e.Text)
	}
	want := []string{"c", "a", "b", "f2", "f9", "d", "i"}
	if !slices.Equal(texts, want) {
		t.Errorf("order: got %v, want %v", texts, want)
	}
}

func TestCompile_TreatsEarlierContributorsAsKnown(t *testing.T) {
	var known string
	for login := range earlierContributors() {
		known = login
		break
	}

	got, err := Compile([]Pending{pending(TypeFix, "a", strings.ToUpper(known), 5)}, nil, "1.9.0", "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}

	if got[0].Entries[0].FirstContribution {
		t.Errorf("%s contributed before 1.8.0 and must not be a first contribution", known)
	}
}
