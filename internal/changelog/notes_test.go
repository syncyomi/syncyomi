package changelog

import (
	"strings"
	"testing"
)

func TestNotes_GroupsEntriesAndOmitsInternalOnes(t *testing.T) {
	release := Release{Version: "1.9.0", Date: "2026-12-10", Entries: []Entry{
		{Type: TypeFix, Text: "Fixed thing.", Author: "bob", PR: 2},
		{Type: TypeInternal, Text: "Plumbing.", Author: "carol", PR: 3},
		{Type: TypeFeature, Text: "New thing.", Author: "alice", PR: 1},
		{Type: TypeDocs, Text: "A guide.", Author: "alice", PR: 4},
		{Type: TypeFeature, Text: "Another new thing.", Author: "alice", PR: 5},
	}}

	got := Notes(release)

	want := `### New

- New thing. (by @alice in #1)
- Another new thing. (by @alice in #5)

### Fixed

- Fixed thing. (by @bob in #2)

### Documentation

- A guide. (by @alice in #4)

Thanks to @bob, @alice for this release.
`
	if got != want {
		t.Errorf("notes:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(got, "Plumbing.") {
		t.Error("internal entry leaked into the notes")
	}
}

func TestNotes_OmitsTheUnknownParts(t *testing.T) {
	tests := []struct {
		name  string
		entry Entry
		line  string
	}{
		{"author and pr", Entry{Type: TypeFix, Text: "T.", Author: "a", PR: 7}, "- T. (by @a in #7)"},
		{"author only", Entry{Type: TypeFix, Text: "T.", Author: "a"}, "- T. (by @a)"},
		{"pr only", Entry{Type: TypeFix, Text: "T.", PR: 7}, "- T. (in #7)"},
		{"neither", Entry{Type: TypeFix, Text: "T."}, "- T."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Notes(Release{Version: "1.9.0", Entries: []Entry{tc.entry}})

			if !strings.Contains(got, "\n"+tc.line+"\n") {
				t.Errorf("notes %q do not contain line %q", got, tc.line)
			}
		})
	}
}

func TestNotes_ThanksEachKnownAuthorOnce(t *testing.T) {
	release := Release{Version: "1.9.0", Entries: []Entry{
		{Type: TypeFix, Text: "a", Author: "Alice"},
		{Type: TypeFix, Text: "b", Author: "alice"},
		{Type: TypeFix, Text: "c", Author: "bob"},
		{Type: TypeFix, Text: "d"},
	}}

	got := Notes(release)

	if !strings.HasSuffix(got, "\nThanks to @Alice, @bob for this release.\n") {
		t.Errorf("unexpected closing line in %q", got)
	}
}

func TestNotes_HasNoThanksWithoutAKnownAuthor(t *testing.T) {
	got := Notes(Release{Version: "1.9.0", Entries: []Entry{{Type: TypeFix, Text: "a"}}})

	if strings.Contains(got, "Thanks") {
		t.Errorf("unexpected thanks line in %q", got)
	}
	if want := "### Fixed\n\n- a\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNotes_SaysSoWhenThereAreNoUserFacingChanges(t *testing.T) {
	tests := []struct {
		name    string
		entries []Entry
	}{
		{"only internal entries", []Entry{{Type: TypeInternal, Text: "Plumbing.", Author: "carol", PR: 3}}},
		{"no entries", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Notes(Release{Version: "1.9.0", Entries: tc.entries})

			if want := "No user-facing changes in this release.\n"; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestNotes_SkipsAGroupWithNoEntries(t *testing.T) {
	got := Notes(Release{Version: "1.9.0", Entries: []Entry{{Type: TypeDocs, Text: "a"}}})

	if strings.Contains(got, "### New") || strings.Contains(got, "### Fixed") {
		t.Errorf("empty group printed in %q", got)
	}
}
