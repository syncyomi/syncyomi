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
		{"feature", "---\ntype: feature\n---\nSign in with a passkey.\n", Change{Type: TypeFeature, Text: "Sign in with a passkey."}},
		{"fix", "---\ntype: fix\n---\nA fix.", Change{Type: TypeFix, Text: "A fix."}},
		{"docs", "---\ntype: docs\n---\nA guide.\n", Change{Type: TypeDocs, Text: "A guide."}},
		{"internal", "---\ntype: internal\n---\nPlumbing.\n", Change{Type: TypeInternal, Text: "Plumbing."}},
		{"windows line endings", "---\r\ntype: fix\r\n---\r\nWorks on Windows.\r\n", Change{Type: TypeFix, Text: "Works on Windows."}},
		{"surrounding blank lines and spaces", "---\ntype:   fix  \n---\n\n\n  Padded text.  \n\n", Change{Type: TypeFix, Text: "Padded text."}},
		{"wrapped paragraph joins into one line", "---\ntype: fix\n---\nFirst half\nsecond half.\n", Change{Type: TypeFix, Text: "First half second half."}},
		{"exactly the maximum length", "---\ntype: fix\n---\n" + strings.Repeat("a", MaxTextLength), Change{Type: TypeFix, Text: strings.Repeat("a", MaxTextLength)}},
		{"length counts characters not bytes", "---\ntype: fix\n---\n" + strings.Repeat("é", MaxTextLength), Change{Type: TypeFix, Text: strings.Repeat("é", MaxTextLength)}},
		{"inline code", "---\ntype: fix\n---\nSet `webauthnOrigin` in config.toml.\n", Change{Type: TypeFix, Text: "Set `webauthnOrigin` in config.toml."}},
		{"byte order mark before the front matter", "\uFEFF---\ntype: fix\n---\nText.\n", Change{Type: TypeFix, Text: "Text."}},
		{"author", "---\ntype: fix\nauthor: kaiserbh\n---\nText.\n", Change{Type: TypeFix, Text: "Text.", Author: "kaiserbh"}},
		{"author before the type", "---\nauthor: kaiserbh\ntype: fix\n---\nText.\n", Change{Type: TypeFix, Text: "Text.", Author: "kaiserbh"}},
		{"author with an at sign", "---\ntype: fix\nauthor: @kaiserbh\n---\nText.\n", Change{Type: TypeFix, Text: "Text.", Author: "kaiserbh"}},
		{"author with surrounding spaces", "---\ntype: fix\nauthor:   Lolle2000la  \n---\nText.\n", Change{Type: TypeFix, Text: "Text.", Author: "Lolle2000la"}},
		{"blank line inside the front matter", "---\n\ntype: fix\n---\nText.\n", Change{Type: TypeFix, Text: "Text."}},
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
		{"unknown key", "---\ntype: fix\nowner: me\n---\nText.\n", `unknown key "owner"`},
		{"bot author", "---\ntype: fix\nauthor: x[bot]\n---\nText.\n", `invalid author "x[bot]"`},
		{"author with a space", "---\ntype: fix\nauthor: two words\n---\nText.\n", `invalid author "two words"`},
		{"author with a slash", "---\ntype: fix\nauthor: a/b\n---\nText.\n", `invalid author "a/b"`},
		{"author with two at signs", "---\ntype: fix\nauthor: @@x\n---\nText.\n", `invalid author "@x"`},
		{"author that is only an at sign", "---\ntype: fix\nauthor: @\n---\nText.\n", "empty author"},
		{"empty author", "---\ntype: fix\nauthor:\n---\nText.\n", "empty author"},
		{"duplicate author", "---\ntype: fix\nauthor: a\nauthor: b\n---\nText.\n", `duplicate key "author"`},
		{"author without a type", "---\nauthor: a\n---\nText.\n", "missing type"},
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
		{"quote", "---\ntype: fix\n---\n> quoted\n", "quotes or tables"},
		{"table row", "---\ntype: fix\n---\n| a | b |\n", "quotes or tables"},
		{"quote on a later line", "---\ntype: fix\n---\nIntro\n> quoted\n", "quotes or tables"},
		{"html", "---\ntype: fix\n---\nUse <b>bold</b>.\n", `contains "<"`},
		{"mention", "---\ntype: fix\n---\nThanks @someone.\n", `contains "@"`},
		{"link", "---\ntype: fix\n---\nSee [the docs](https://example.com).\n", `contains "]("`},
		{"image", "---\ntype: fix\n---\n![alt](x.png)\n", `contains "!["`},
		{"bare url", "---\ntype: fix\n---\nSee https://example.com for more.\n", `contains "://"`},
		{"link definition", "---\ntype: fix\n---\n[a]: example.com\n", `contains "]:"`},
		{"code fence", "---\ntype: fix\n---\nRun ```this``` now.\n", "code fence"},
		{"control character", "---\ntype: fix\n---\nBell\x07here.\n", "control character U+0007"},
		{"tab", "---\ntype: fix\n---\nTab\there.\n", "control character U+0009"},
		{"bidi override", "---\ntype: fix\n---\nEvil\u202Etext.\n", "format character U+202E"},
		{"zero width space", "---\ntype: fix\n---\nZero\u200Bwidth.\n", "format character U+200B"},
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
