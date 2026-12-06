package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/changelog"
)

type stubLogins struct {
	bySHA map[string]string
	types map[string]string
	err   error
	asked []string

	userTypes map[string]string
	userErr   error
	userAsked []string
}

func (s *stubLogins) UserType(login string) (string, error) {
	s.userAsked = append(s.userAsked, login)
	if s.userErr != nil {
		return "", s.userErr
	}
	if kind, ok := s.userTypes[login]; ok {
		return kind, nil
	}
	return "User", nil
}

func (s *stubLogins) Account(sha string) (account, error) {
	s.asked = append(s.asked, sha)
	if s.err != nil {
		return account{}, s.err
	}
	kind := "User"
	if k, ok := s.types[sha]; ok {
		kind = k
	}
	return account{Login: s.bySHA[sha], Type: kind}, nil
}

type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	r.write("internal/changelog/releases.json", "[]\n")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	full := append([]string{"-c", "user.name=Tester", "-c", "user.email=tester@example.com", "-c", "commit.gpgsign=false", "-C", r.dir}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) write(rel, content string) {
	r.t.Helper()
	path := filepath.Join(r.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) read(rel string) string {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.dir, rel))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(data)
}

func (r *repo) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(r.dir, rel))
	return err == nil
}

func (r *repo) commit(subject string, paths ...string) string {
	r.t.Helper()
	r.git(append([]string{"add", "--"}, paths...)...)
	r.git("commit", "-q", "-m", subject)
	return r.git("rev-parse", "HEAD")
}

func changeFile(changeType, text string) string {
	return "---\ntype: " + changeType + "\n---\n" + text + "\n"
}

type result struct {
	code           int
	stdout, stderr string
}

func (r *repo) run(logins accountLookup, args ...string) result {
	r.t.Helper()
	return r.runWith(logins, nil, args...)
}

func (r *repo) runWith(logins accountLookup, old archive, args ...string) result {
	r.t.Helper()
	var stdout, stderr bytes.Buffer
	d := deps{
		history:  func(dir string) history { return gitHistory{dir: dir} },
		archive:  func(string) archive { return old },
		accounts: logins,
		now:      func() time.Time { return time.Date(2026, 12, 9, 23, 30, 0, 0, time.UTC) },
	}
	code := run(append(args, "--dir", r.dir), &stdout, &stderr, d)
	return result{code, stdout.String(), stderr.String()}
}

func releases(t *testing.T, r *repo) []changelog.Release {
	t.Helper()
	got, err := changelog.ParseReleases([]byte(r.read("internal/changelog/releases.json")))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestCheck_AcceptsValidFilesAndIgnoresTheReadme(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/README.md", "# How to write a change file\n")
	r.write(".changes/good.md", changeFile("fix", "Fixed."))
	r.write(".changes/notes.txt", "not a change")

	got := r.run(&stubLogins{}, "check")

	if got.code != 0 {
		t.Errorf("exit: got %d, want 0 (stderr %q)", got.code, got.stderr)
	}
}

func TestCheck_RejectsASymlinkedChangeFile(t *testing.T) {
	r := newRepo(t)
	r.write("elsewhere.md", changeFile("fix", "Fixed."))
	if err := os.MkdirAll(filepath.Join(r.dir, ".changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(r.dir, "elsewhere.md"), filepath.Join(r.dir, ".changes/link.md")); err != nil {
		t.Skipf("cannot create a symlink: %v", err)
	}

	got := r.run(&stubLogins{}, "check")

	if got.code != 1 || !strings.Contains(got.stderr, "link.md") || !strings.Contains(got.stderr, "symlink") {
		t.Errorf("exit %d, stderr %q", got.code, got.stderr)
	}
}

func TestCheck_AcceptsAMissingChangesDirectory(t *testing.T) {
	r := newRepo(t)

	got := r.run(&stubLogins{}, "check")

	if got.code != 0 {
		t.Errorf("exit: got %d, want 0 (stderr %q)", got.code, got.stderr)
	}
}

func TestCheck_ReportsOneLinePerBadFile(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/good.md", changeFile("fix", "Fixed."))
	r.write(".changes/bad-type.md", changeFile("chore", "Nope."))
	r.write(".changes/empty.md", changeFile("fix", ""))

	got := r.run(&stubLogins{}, "check")

	if got.code != 1 {
		t.Fatalf("exit: got %d, want 1", got.code)
	}
	lines := strings.Split(strings.TrimSpace(got.stderr), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2: %q", len(lines), got.stderr)
	}
	if !strings.Contains(lines[0], "bad-type.md") || !strings.Contains(lines[1], "empty.md") {
		t.Errorf("lines do not name their files in order: %q", lines)
	}
}

func TestRelease_CompilesPendingFilesIntoTheHistoryAndDeletesThem(t *testing.T) {
	r := newRepo(t)
	r.write("internal/changelog/releases.json", `[
  {"version":"1.8.0","date":"2026-12-01","entries":[{"type":"fix","text":"Old.","author":"veteran","pr":1,"first_contribution":false}]}
]
`)
	r.commit("chore: seed", "internal/changelog/releases.json")
	r.write(".changes/README.md", "# Readme\n")
	r.write(".changes/passkeys.md", changeFile("feature", "Passkeys."))
	shaPasskeys := r.commit("feat(auth): passkeys (#12)", ".changes/README.md", ".changes/passkeys.md")
	r.write(".changes/typo.md", changeFile("fix", "A typo."))
	shaTypo := r.commit("fix: typo", ".changes/typo.md")
	logins := &stubLogins{bySHA: map[string]string{shaPasskeys: "newbie", shaTypo: "Veteran"}}

	got := r.run(logins, "release", "--version", "1.9.0")

	if got.code != 0 {
		t.Fatalf("exit: got %d, want 0 (stderr %q)", got.code, got.stderr)
	}
	history := releases(t, r)
	if len(history) != 2 || history[0].Version != "1.9.0" || history[0].Date != "2026-12-09" {
		t.Fatalf("unexpected history: %+v", history)
	}
	want := []changelog.Entry{
		{Type: changelog.TypeFeature, Text: "Passkeys.", Author: "newbie", PR: 12, FirstContribution: true},
		{Type: changelog.TypeFix, Text: "A typo.", Author: "Veteran", PR: 0, FirstContribution: false},
	}
	if len(history[0].Entries) != 2 || history[0].Entries[0] != want[0] || history[0].Entries[1] != want[1] {
		t.Errorf("entries: got %+v, want %+v", history[0].Entries, want)
	}
	if r.exists(".changes/passkeys.md") || r.exists(".changes/typo.md") {
		t.Error("compiled change files were not deleted")
	}
	if !r.exists(".changes/README.md") {
		t.Error("the readme was deleted")
	}
	if !strings.HasSuffix(r.read("internal/changelog/releases.json"), "]\n") {
		t.Error("releases.json does not end with one newline")
	}
}

func TestRelease_UsesTheGivenDate(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/a.md", changeFile("fix", "A."))
	r.commit("fix: a (#3)", ".changes/a.md")

	got := r.run(&stubLogins{}, "release", "--version", "1.9.0", "--date", "2027-01-02")

	if got.code != 0 {
		t.Fatalf("exit: got %d (stderr %q)", got.code, got.stderr)
	}
	if date := releases(t, r)[0].Date; date != "2027-01-02" {
		t.Errorf("date: got %s, want 2027-01-02", date)
	}
}

func TestRelease_WithNothingPendingChangesNothing(t *testing.T) {
	r := newRepo(t)
	r.write("internal/changelog/releases.json", "[ ]\n")
	r.write(".changes/README.md", "# Readme\n")

	got := r.run(&stubLogins{}, "release", "--version", "1.9.0")

	if got.code != 0 {
		t.Fatalf("exit: got %d (stderr %q)", got.code, got.stderr)
	}
	if body := r.read("internal/changelog/releases.json"); body != "[ ]\n" {
		t.Errorf("releases.json was rewritten: %q", body)
	}
}

func TestRelease_RunTwiceLeavesTheSecondRunEmpty(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/a.md", changeFile("fix", "A."))
	r.commit("fix: a (#3)", ".changes/a.md")
	r.run(&stubLogins{}, "release", "--version", "1.9.0")
	first := r.read("internal/changelog/releases.json")

	got := r.run(&stubLogins{}, "release", "--version", "1.9.0")

	if got.code != 0 || r.read("internal/changelog/releases.json") != first {
		t.Errorf("second run changed the history (exit %d)", got.code)
	}
}

func TestRelease_MergesIntoAVersionAlreadyCompiled(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/a.md", changeFile("fix", "A."))
	r.commit("fix: a (#3)", ".changes/a.md")
	r.run(&stubLogins{}, "release", "--version", "1.9.0")
	r.write(".changes/b.md", changeFile("docs", "B."))
	r.commit("docs: b (#4)", ".changes/b.md")

	got := r.run(&stubLogins{}, "release", "--version", "1.9.0")

	if got.code != 0 {
		t.Fatalf("exit: got %d (stderr %q)", got.code, got.stderr)
	}
	history := releases(t, r)
	if len(history) != 1 || len(history[0].Entries) != 2 {
		t.Errorf("want one release with two entries, got %+v", history)
	}
}

func TestRelease_FallsBackToNoAuthorWhenTheLookupFails(t *testing.T) {
	tests := []struct {
		name   string
		logins *stubLogins
	}{
		{"lookup error", &stubLogins{err: errors.New("gh: not found")}},
		{"no login", &stubLogins{}},
		{"unsafe login", &stubLogins{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepo(t)
			r.write(".changes/a.md", changeFile("fix", "A."))
			sha := r.commit("fix: a (#3)", ".changes/a.md")
			switch tc.name {
			case "no login":
				tc.logins.bySHA = map[string]string{sha: ""}
			case "unsafe login":
				tc.logins.bySHA = map[string]string{sha: "bad login\n@evil"}
			}

			got := r.run(tc.logins, "release", "--version", "1.9.0")

			if got.code != 0 {
				t.Fatalf("exit: got %d, want 0 (stderr %q)", got.code, got.stderr)
			}
			if !strings.Contains(got.stderr, "warning") || !strings.Contains(got.stderr, "a.md") {
				t.Errorf("no warning naming the file: %q", got.stderr)
			}
			entry := releases(t, r)[0].Entries[0]
			if entry.Author != "" || entry.PR != 3 {
				t.Errorf("entry: got %+v, want empty author and pr 3", entry)
			}
		})
	}
}

func TestRelease_CreditsOnlyHumanAccounts(t *testing.T) {
	tests := []struct {
		name       string
		login      string
		accountTyp string
		want       string
		warning    string
	}{
		{"a user", "alice", "User", "alice", ""},
		{"an organization", "some-org", "Organization", "some-org", ""},
		{"a bot with a plain login", "release-helper", "Bot", "", "release-helper"},
		{"a bot with the bot suffix", "dependabot[bot]", "Bot", "", "dependabot[bot]"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepo(t)
			r.write(".changes/a.md", changeFile("fix", "A."))
			sha := r.commit("fix: a (#3)", ".changes/a.md")
			logins := &stubLogins{bySHA: map[string]string{sha: tc.login}, types: map[string]string{sha: tc.accountTyp}}

			got := r.run(logins, "release", "--version", "1.9.0")

			if got.code != 0 {
				t.Fatalf("exit: got %d, want 0 (stderr %q)", got.code, got.stderr)
			}
			entry := releases(t, r)[0].Entries[0]
			if entry.Author != tc.want || entry.PR != 3 {
				t.Errorf("entry: got %+v, want author %q and pr 3", entry, tc.want)
			}
			if tc.warning == "" && got.stderr != "" {
				t.Errorf("unexpected stderr %q", got.stderr)
			}
			if tc.warning != "" && (!strings.Contains(got.stderr, "a.md") || !strings.Contains(got.stderr, tc.warning)) {
				t.Errorf("warning should name the file and %q: %q", tc.warning, got.stderr)
			}
		})
	}
}

func authoredChangeFile(changeType, author, text string) string {
	return "---\ntype: " + changeType + "\nauthor: " + author + "\n---\n" + text + "\n"
}

func TestRelease_AnAuthorLineWinsAndSkipsTheLookup(t *testing.T) {
	tests := []struct {
		name    string
		account string
		kind    string
		author  string
		want    string
	}{
		{"over a user", "someone-else", "User", "kaiserbh", "kaiserbh"},
		{"over a bot that opened the PR", "agent-account", "Bot", "kaiserbh", "kaiserbh"},
		{"with an at sign", "agent-account", "Bot", "@kaiserbh", "kaiserbh"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepo(t)
			r.write(".changes/a.md", authoredChangeFile("fix", tc.author, "A."))
			sha := r.commit("fix: a (#3)", ".changes/a.md")
			logins := &stubLogins{bySHA: map[string]string{sha: tc.account}, types: map[string]string{sha: tc.kind}}

			got := r.run(logins, "release", "--version", "1.9.0")

			if got.code != 0 || strings.Contains(got.stderr, "warning") {
				t.Fatalf("exit %d, stderr %q", got.code, got.stderr)
			}
			entry := releases(t, r)[0].Entries[0]
			if entry.Author != tc.want || entry.PR != 3 {
				t.Errorf("entry: got %+v, want author %q and pr 3", entry, tc.want)
			}
			if len(logins.asked) != 0 {
				t.Errorf("the account was looked up anyway: %v", logins.asked)
			}
		})
	}
}

func TestRelease_AnAuthorLineSurvivesAFailedCommitLookup(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *repo)
	}{
		{"git cannot read the history", func(r *repo) {}},
		{"no commit adds the file", func(r *repo) { r.commit("chore: seed", "internal/changelog/releases.json") }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepo(t)
			tc.setup(r)
			r.write(".changes/a.md", authoredChangeFile("fix", "kaiserbh", "A."))

			got := r.run(&stubLogins{}, "release", "--version", "1.9.0")

			if got.code != 0 {
				t.Fatalf("exit %d, stderr %q", got.code, got.stderr)
			}
			entry := releases(t, r)[0].Entries[0]
			if entry.Author != "kaiserbh" || entry.PR != 0 {
				t.Errorf("entry: got %+v, want author kaiserbh and pr 0", entry)
			}
			var warnings []string
			for _, line := range strings.Split(got.stderr, "\n") {
				if strings.HasPrefix(line, "warning:") {
					warnings = append(warnings, line)
				}
			}
			if len(warnings) != 1 || !strings.Contains(warnings[0], "a.md") || !strings.Contains(warnings[0], "no PR recorded") {
				t.Fatalf("want one warning naming the file and the missing PR, got %q", warnings)
			}
			if strings.Contains(warnings[0], "author") || strings.Contains(warnings[0], "kaiserbh") {
				t.Errorf("the warning must not mention the author: %q", warnings[0])
			}
		})
	}
}

func TestRelease_SaysWhenItUsesAnAuthorLine(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/a.md", authoredChangeFile("fix", "@kaiserbh", "A."))
	r.write(".changes/b.md", changeFile("fix", "B."))
	shaA := r.commit("fix: both (#3)", ".changes/a.md", ".changes/b.md")

	got := r.run(&stubLogins{bySHA: map[string]string{shaA: "someone"}}, "release", "--version", "1.9.0")

	if want := "info: .changes/a.md: credits @kaiserbh (author line)\n"; !strings.Contains(got.stderr, want) {
		t.Errorf("stderr %q does not contain %q", got.stderr, want)
	}
	if strings.Contains(got.stderr, "b.md") {
		t.Errorf("a file without an author line was mentioned: %q", got.stderr)
	}
}

func TestRelease_FailsWhenAnAuthorLineNamesABot(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/a.md", authoredChangeFile("fix", "helper-bot", "A."))
	r.write(".changes/b.md", changeFile("fix", "B."))
	r.commit("fix: both (#3)", ".changes/a.md", ".changes/b.md")
	logins := &stubLogins{userTypes: map[string]string{"helper-bot": "Bot"}}

	got := r.run(logins, "release", "--version", "1.9.0")

	if got.code != 1 || !strings.Contains(got.stderr, ".changes/a.md") || !strings.Contains(got.stderr, "helper-bot") {
		t.Errorf("exit %d, stderr %q", got.code, got.stderr)
	}
	if !r.exists(".changes/a.md") || !r.exists(".changes/b.md") || r.read("internal/changelog/releases.json") != "[]\n" {
		t.Error("a failed release touched the repository")
	}
}

func TestRelease_KeepsAnAuthorLineWhenTheBotCheckCannotRun(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/a.md", authoredChangeFile("fix", "kaiserbh", "A."))
	r.commit("fix: a (#3)", ".changes/a.md")
	logins := &stubLogins{userErr: errors.New("gh: offline")}

	got := r.run(logins, "release", "--version", "1.9.0")

	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.stderr)
	}
	if entry := releases(t, r)[0].Entries[0]; entry.Author != "kaiserbh" || entry.PR != 3 {
		t.Errorf("entry: got %+v", entry)
	}
	if !strings.Contains(got.stderr, "warning: .changes/a.md") || !strings.Contains(got.stderr, "offline") {
		t.Errorf("no warning about the unverified author: %q", got.stderr)
	}
}

func TestRelease_ChecksNoAccountForAFileWithoutAnAuthorLine(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/a.md", changeFile("fix", "A."))
	sha := r.commit("fix: a (#3)", ".changes/a.md")
	logins := &stubLogins{bySHA: map[string]string{sha: "alice"}}

	r.run(logins, "release", "--version", "1.9.0")

	if len(logins.userAsked) != 0 {
		t.Errorf("users were looked up: %v", logins.userAsked)
	}
}

func TestCheck_ListsFilesWithAnAuthorLineWithoutTheNetwork(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/a.md", authoredChangeFile("fix", "@kaiserbh", "A."))
	r.write(".changes/b.md", changeFile("fix", "B."))
	logins := &stubLogins{}

	got := r.run(logins, "check")

	want := ".changes/a.md: credits @kaiserbh (author line)\n2 change file(s) valid\n"
	if got.code != 0 || got.stdout != want {
		t.Errorf("exit %d, stdout %q, want %q", got.code, got.stdout, want)
	}
	if len(logins.userAsked) != 0 || len(logins.asked) != 0 {
		t.Error("check made a lookup")
	}
}

func TestRelease_ComputesFirstContributionFromTheAuthorLine(t *testing.T) {
	r := newRepo(t)
	r.write("internal/changelog/releases.json", `[
  {"version":"1.8.0","date":"2026-12-01","entries":[{"type":"fix","text":"Old.","author":"veteran","pr":1,"first_contribution":false}]}
]
`)
	r.commit("chore: seed", "internal/changelog/releases.json")
	r.write(".changes/a.md", authoredChangeFile("fix", "newbie", "A."))
	r.write(".changes/b.md", authoredChangeFile("fix", "veteran", "B."))
	r.commit("fix: both (#3)", ".changes/a.md", ".changes/b.md")

	got := r.run(&stubLogins{}, "release", "--version", "1.9.0")

	if got.code != 0 {
		t.Fatalf("exit %d, stderr %q", got.code, got.stderr)
	}
	for _, e := range releases(t, r)[0].Entries {
		if want := e.Author == "newbie"; e.FirstContribution != want {
			t.Errorf("entry %+v: first_contribution should be %v", e, want)
		}
	}
}

func TestCheck_RejectsAnInvalidAuthorLine(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/bad.md", authoredChangeFile("fix", "x[bot]", "Text."))

	got := r.run(&stubLogins{}, "check")

	if got.code != 1 || !strings.Contains(got.stderr, "bad.md") || !strings.Contains(got.stderr, "x[bot]") {
		t.Errorf("exit %d, stderr %q", got.code, got.stderr)
	}
}

func TestRelease_ToleratesAFileThatWasNeverCommitted(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/a.md", changeFile("fix", "A."))

	got := r.run(&stubLogins{}, "release", "--version", "1.9.0")

	if got.code != 0 {
		t.Fatalf("exit: got %d (stderr %q)", got.code, got.stderr)
	}
	entry := releases(t, r)[0].Entries[0]
	if entry.Author != "" || entry.PR != 0 || !strings.Contains(got.stderr, "warning") {
		t.Errorf("entry %+v, stderr %q", entry, got.stderr)
	}
}

func TestRelease_ChangesNothingWhenAFileIsInvalid(t *testing.T) {
	r := newRepo(t)
	r.write(".changes/good.md", changeFile("fix", "Fixed."))
	r.write(".changes/bad.md", changeFile("nope", "Bad."))

	got := r.run(&stubLogins{}, "release", "--version", "1.9.0")

	if got.code != 1 || !strings.Contains(got.stderr, "bad.md") {
		t.Errorf("exit %d, stderr %q", got.code, got.stderr)
	}
	if !r.exists(".changes/good.md") || r.read("internal/changelog/releases.json") != "[]\n" {
		t.Error("a failed release touched the repository")
	}
}

func TestRun_RejectsBadUsage(t *testing.T) {
	r := newRepo(t)
	tests := []struct {
		name string
		args []string
	}{
		{"no subcommand", nil},
		{"unknown subcommand", []string{"publish"}},
		{"release without version", []string{"release"}},
		{"release with a bad version", []string{"release", "--version", "v1.9"}},
		{"release with a bad date", []string{"release", "--version", "1.9.0", "--date", "tomorrow"}},
		{"notes without version", []string{"notes"}},
		{"unknown flag", []string{"check", "--nope"}},
		{"check with a version", []string{"check", "--version", "1.9.0"}},
		{"check with a date", []string{"check", "--date", "2026-12-10"}},
		{"notes with a date", []string{"notes", "--version", "1.9.0", "--date", "2026-12-10"}},
		{"stray argument", []string{"check", "extra"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := r.run(&stubLogins{}, tc.args...)

			if got.code != 2 {
				t.Errorf("exit: got %d, want 2 (stderr %q)", got.code, got.stderr)
			}
		})
	}
}

func TestNotes_PrintsTheReleaseAsMarkdown(t *testing.T) {
	r := newRepo(t)
	r.write("internal/changelog/releases.json", `[{"version":"1.9.0","date":"2026-12-09","entries":[
  {"type":"feature","text":"New.","author":"alice","pr":5,"first_contribution":true},
  {"type":"internal","text":"Hidden.","author":"bob","pr":6,"first_contribution":false}
]}]
`)

	got := r.run(&stubLogins{}, "notes", "--version", "1.9.0")

	want := "### New\n\n- New. (by @alice in #5)\n\nThanks to @alice for this release.\n"
	if got.code != 0 || got.stdout != want {
		t.Errorf("exit %d, stdout %q, want %q", got.code, got.stdout, want)
	}
}

func TestNotes_FailsForAnUnknownVersion(t *testing.T) {
	r := newRepo(t)

	got := r.run(&stubLogins{}, "notes", "--version", "9.9.9")

	if got.code != 1 || !strings.Contains(got.stderr, "9.9.9") {
		t.Errorf("exit %d, stderr %q", got.code, got.stderr)
	}
}

func TestPullRequestNumber(t *testing.T) {
	tests := []struct {
		subject string
		want    int
	}{
		{"feat(auth): sign in with passkeys (#348)", 348},
		{"fix: a thing (#7)  ", 7},
		{"fix: mentions (#5) in the middle", 0},
		{"fix: no number", 0},
		{"fix: huge (#99999999999999999999)", 0},
	}
	for _, tc := range tests {
		t.Run(tc.subject, func(t *testing.T) {
			if got := pullRequestNumber(tc.subject); got != tc.want {
				t.Errorf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestGHArgs_QueryTheCommitInTheConfiguredRepository(t *testing.T) {
	got := strings.Join(ghArgs("owner/name", "abc123"), " ")

	if want := "api repos/owner/name/commits/abc123 --jq [.author.login, .author.type] | @tsv"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGHUserArgs_QueryTheAccountType(t *testing.T) {
	got := strings.Join(ghUserArgs("octo-cat"), " ")

	if want := "api users/octo-cat --jq .type"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParseAccount(t *testing.T) {
	tests := []struct {
		output string
		want   account
	}{
		{"kaiserbh\tUser\n", account{Login: "kaiserbh", Type: "User"}},
		{"renovate-helper\tBot\n", account{Login: "renovate-helper", Type: "Bot"}},
		{"\t\n", account{}},
		{"", account{}},
	}
	for _, tc := range tests {
		t.Run(tc.output, func(t *testing.T) {
			if got := parseAccount(tc.output); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestRepositoryFromEnv(t *testing.T) {
	tests := []struct {
		value   string
		want    string
		wantErr bool
	}{
		{"", "syncyomi/syncyomi", false},
		{"owner/name", "owner/name", false},
		{"owner/name; rm -rf", "", true},
		{"no-slash", "", true},
		{"../x/y", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.value, func(t *testing.T) {
			got, err := repositoryFromEnv(tc.value)

			if (err != nil) != tc.wantErr || got != tc.want {
				t.Errorf("got %q, %v; want %q, error %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
