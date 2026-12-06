package changelog

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestReleases_EmbeddedHistoryIsValid(t *testing.T) {
	releases, err := Releases()
	if err != nil {
		t.Fatal(err)
	}

	if len(releases) == 0 {
		t.Fatal("the embedded history is empty")
	}
	for _, r := range releases {
		if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
			t.Errorf("release %s: bad date %q", r.Version, r.Date)
		}
		if len(r.Entries) == 0 {
			t.Errorf("release %s has no entries", r.Version)
		}
		for _, e := range r.Entries {
			if !e.Type.valid() || e.Text == "" || utf8.RuneCountInString(e.Text) > MaxTextLength {
				t.Errorf("release %s: bad entry %+v", r.Version, e)
			}
		}
	}
}

func TestReleases_EmbeddedEntriesAreInCompileOrder(t *testing.T) {
	releases, err := Releases()
	if err != nil {
		t.Fatal(err)
	}

	for _, r := range releases {
		if !slices.IsSortedFunc(r.Entries, compareEntries) {
			t.Errorf("release %s entries are not ordered by type, pr and text", r.Version)
		}
	}
}

func TestReleases_EmbeddedFileIsInTheToolsFormat(t *testing.T) {
	releases, err := Releases()
	if err != nil {
		t.Fatal(err)
	}

	data, err := MarshalReleases(releases)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(data, releasesJSON) {
		t.Error("releases.json differs from what the tool would write; regenerate its formatting")
	}
}

func TestParseReleases_RoundTripsThroughMarshal(t *testing.T) {
	want := []Release{
		{Version: "1.9.0", Date: "2026-12-10", Entries: []Entry{{Type: TypeFeature, Text: "Tom & Jerry.", Author: "a", PR: 3, FirstContribution: true}}},
		{Version: "1.8.0", Date: "2026-12-02", Entries: nil},
	}

	data, err := MarshalReleases(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseReleases(data)
	if err != nil {
		t.Fatal(err)
	}

	want[1].Entries = []Entry{}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("releases:\ngot  %+v\nwant %+v", got, want)
	}
	if !bytes.HasSuffix(data, []byte("}\n]\n")) {
		t.Errorf("output does not end with a closed array and one newline: %q", data[max(0, len(data)-10):])
	}
	if !bytes.Contains(data, []byte(`"Tom & Jerry."`)) {
		t.Errorf("ampersand was escaped: %s", data)
	}
	if !bytes.Contains(data, []byte(`"entries": []`)) {
		t.Errorf("empty entries must be an array, not null: %s", data)
	}
}

func TestParseReleases_RejectsInvalidHistory(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{"not json", `nope`},
		{"not an array", `{}`},
		{"unknown field", `[{"version":"1.0.0","date":"2026-01-01","entries":[],"extra":1}]`},
		{"bad version", `[{"version":"v1","date":"2026-01-01","entries":[]}]`},
		{"bad date", `[{"version":"1.0.0","date":"yesterday","entries":[]}]`},
		{"unknown type", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"chore","text":"x","author":"","pr":0,"first_contribution":false}]}]`},
		{"empty text", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"fix","text":"","author":"","pr":0,"first_contribution":false}]}]`},
		{"negative pr", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"fix","text":"x","author":"","pr":-1,"first_contribution":false}]}]`},
		{"oldest first", `[{"version":"1.0.0","date":"2026-01-01","entries":[]},{"version":"1.1.0","date":"2026-02-01","entries":[]}]`},
		{"duplicate version", `[{"version":"1.0.0","date":"2026-01-01","entries":[]},{"version":"1.0.0","date":"2026-01-01","entries":[]}]`},
		{"html in text", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"fix","text":"a <b>","author":"","pr":0,"first_contribution":false}]}]`},
		{"mention in text", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"fix","text":"thanks @x","author":"","pr":0,"first_contribution":false}]}]`},
		{"bidi in text", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"fix","text":"a\u202Eb","author":"","pr":0,"first_contribution":false}]}]`},
		{"multi-line text", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"fix","text":"a\nb","author":"","pr":0,"first_contribution":false}]}]`},
		{"text too long", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"fix","text":"` + strings.Repeat("a", MaxTextLength+1) + `","author":"","pr":0,"first_contribution":false}]}]`},
		{"author with a space", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"fix","text":"x","author":"bad login","pr":0,"first_contribution":false}]}]`},
		{"author with an at sign", `[{"version":"1.0.0","date":"2026-01-01","entries":[{"type":"fix","text":"x","author":"@evil","pr":0,"first_contribution":false}]}]`},
		{"trailing data", `[] []`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseReleases([]byte(tc.json)); err == nil {
				t.Error("got no error, want one")
			}
		})
	}
}

func TestParseReleases_AcceptsAnEmptyHistory(t *testing.T) {
	got, err := ParseReleases([]byte("[]\n"))
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 0 {
		t.Errorf("got %d releases, want 0", len(got))
	}
	if strings.TrimSpace(string(mustMarshal(t, got))) != "[]" {
		t.Error("an empty history must marshal to []")
	}
}

func mustMarshal(t *testing.T, r []Release) []byte {
	t.Helper()
	data, err := MarshalReleases(r)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEarlierContributors_AreValidLogins(t *testing.T) {
	logins := earlierContributors()

	if len(logins) == 0 {
		t.Fatal("no earlier contributors are embedded")
	}
	for login := range logins {
		if !ValidLogin(login) {
			t.Errorf("embedded login %q is not a valid GitHub login", login)
		}
	}
}

func TestCheckVersionAndDate(t *testing.T) {
	if err := CheckVersion("1.9.0"); err != nil {
		t.Errorf("1.9.0: %v", err)
	}
	if err := CheckVersion("v1.9"); err == nil {
		t.Error("v1.9: got no error")
	}
	if err := CheckDate("2026-12-10"); err != nil {
		t.Errorf("2026-12-10: %v", err)
	}
	if err := CheckDate("10/12/2026"); err == nil {
		t.Error("10/12/2026: got no error")
	}
}
