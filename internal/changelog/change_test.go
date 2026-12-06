package changelog

import (
	"strings"
	"testing"
)

func TestParseChange_AcceptsValidFiles(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    Change
	}{
		{"feature", "---\ntype: feature\n---\nSign in with a passkey.\n", Change{TypeFeature, "Sign in with a passkey."}},
		{"fix", "---\ntype: fix\n---\nA fix.", Change{TypeFix, "A fix."}},
		{"docs", "---\ntype: docs\n---\nA guide.\n", Change{TypeDocs, "A guide."}},
		{"internal", "---\ntype: internal\n---\nPlumbing.\n", Change{TypeInternal, "Plumbing."}},
		{"windows line endings", "---\r\ntype: fix\r\n---\r\nWorks on Windows.\r\n", Change{TypeFix, "Works on Windows."}},
		{"surrounding blank lines and spaces", "---\ntype:   fix  \n---\n\n\n  Padded text.  \n\n", Change{TypeFix, "Padded text."}},
		{"wrapped paragraph joins into one line", "---\ntype: fix\n---\nFirst half\nsecond half.\n", Change{TypeFix, "First half second half."}},
		{"exactly the maximum length", "---\ntype: fix\n---\n" + strings.Repeat("a", MaxTextLength), Change{TypeFix, strings.Repeat("a", MaxTextLength)}},
		{"length counts characters not bytes", "---\ntype: fix\n---\n" + strings.Repeat("é", MaxTextLength), Change{TypeFix, strings.Repeat("é", MaxTextLength)}},
		{"blank line inside the front matter", "---\n\ntype: fix\n---\nText.\n", Change{TypeFix, "Text."}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseChange("x.md", []byte(tc.content))
			if err != nil {
				t.Fatalf("got error %v, want none", err)
			}
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseChange_RejectsInvalidFilesNamingFileAndProblem(t *testing.T) {
	tests := []struct {
		name    string
		content string
		problem string
	}{
		{"empty file", "", "front matter"},
		{"no front matter", "Just text.\n", "front matter"},
		{"unterminated front matter", "---\ntype: fix\nText.\n", "front matter"},
		{"missing type", "---\n---\nText.\n", "missing type"},
		{"unknown type", "---\ntype: chore\n---\nText.\n", `unknown type "chore"`},
		{"empty type", "---\ntype:\n---\nText.\n", "missing type"},
		{"unknown key", "---\ntype: fix\nauthor: me\n---\nText.\n", `unknown key "author"`},
		{"duplicate key", "---\ntype: fix\ntype: feature\n---\nText.\n", `duplicate key "type"`},
		{"line without a colon", "---\ntype fix\n---\nText.\n", "key: value"},
		{"empty body", "---\ntype: fix\n---\n", "empty"},
		{"blank body", "---\ntype: fix\n---\n  \n\n", "empty"},
		{"two paragraphs", "---\ntype: fix\n---\nOne.\n\nTwo.\n", "one paragraph"},
		{"heading", "---\ntype: fix\n---\n# Title\n", "headings or lists"},
		{"dash list", "---\ntype: fix\n---\n- item\n", "headings or lists"},
		{"star list", "---\ntype: fix\n---\n* item\n", "headings or lists"},
		{"numbered list", "---\ntype: fix\n---\n1. item\n", "headings or lists"},
		{"list on a later line", "---\ntype: fix\n---\nIntro\n- item\n", "headings or lists"},
		{"one character too long", "---\ntype: fix\n---\n" + strings.Repeat("a", MaxTextLength+1), "at most 300"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseChange(".changes/bad.md", []byte(tc.content))
			if err == nil {
				t.Fatal("got no error, want one")
			}
			if !strings.Contains(err.Error(), ".changes/bad.md") {
				t.Errorf("error %q does not name the file", err)
			}
			if !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("error %q does not mention %q", err, tc.problem)
			}
		})
	}
}
