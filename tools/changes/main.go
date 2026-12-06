package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/changelog"
)

const (
	changesDir   = ".changes"
	releasesFile = "internal/changelog/releases.json"

	exitOK      = 0
	exitProblem = 1
	exitUsage   = 2
)

type deps struct {
	history  func(dir string) history
	archive  func(dir string) archive
	accounts accountLookup
	now      func() time.Time
}

func main() {
	repository, err := repositoryFromEnv(os.Getenv("GITHUB_REPOSITORY"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "changes:", err)
		os.Exit(exitUsage)
	}
	d := deps{
		history:  func(dir string) history { return gitHistory{dir: dir} },
		archive:  func(dir string) archive { return gitArchive{dir: dir, repository: repository} },
		accounts: ghAccounts{repository: repository},
		now:      time.Now,
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, d))
}

func run(args []string, stdout, stderr io.Writer, d deps) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: changes check | release --version X.Y.Z [--date YYYY-MM-DD] | notes --version X.Y.Z | backfill  (all take [--dir DIR])")
		return exitUsage
	}

	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", ".", "repository root")

	var execute func() int
	switch args[0] {
	case "check":
		execute = func() int { return runCheck(*dir, stdout, stderr) }
	case "release":
		version := flags.String("version", "", "release version, MAJOR.MINOR.PATCH")
		date := flags.String("date", "", "release date, YYYY-MM-DD (default today, UTC)")
		execute = func() int {
			if *date == "" {
				*date = d.now().UTC().Format(time.DateOnly)
			}
			if err := errors.Join(changelog.CheckVersion(*version), changelog.CheckDate(*date)); err != nil {
				fmt.Fprintln(stderr, "changes:", err)
				return exitUsage
			}
			return runRelease(*dir, *version, *date, stderr, d)
		}
	case "notes":
		version := flags.String("version", "", "release version, MAJOR.MINOR.PATCH")
		execute = func() int {
			if err := changelog.CheckVersion(*version); err != nil {
				fmt.Fprintln(stderr, "changes:", err)
				return exitUsage
			}
			return runNotes(*dir, *version, stdout, stderr)
		}
	case "backfill":
		execute = func() int { return runBackfill(*dir, stdout, stderr, d) }
	default:
		fmt.Fprintf(stderr, "changes: unknown subcommand %q\n", args[0])
		return exitUsage
	}

	if err := flags.Parse(args[1:]); err != nil {
		return exitUsage
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "changes: unexpected argument %q\n", flags.Arg(0))
		return exitUsage
	}
	return execute()
}

func runCheck(dir string, stdout, stderr io.Writer) int {
	files, problems := loadPending(dir)
	if reportProblems(stderr, problems) {
		return exitProblem
	}
	for _, file := range files {
		if file.change.Author != "" {
			fmt.Fprintln(stdout, authorLineNote(file))
		}
	}
	fmt.Fprintf(stdout, "%d change file(s) valid\n", len(files))
	return exitOK
}

func runRelease(dir, version, date string, stderr io.Writer, d deps) int {
	files, problems := loadPending(dir)
	if reportProblems(stderr, problems) {
		return exitProblem
	}
	if len(files) == 0 {
		return exitOK
	}

	existing, err := readReleases(dir)
	if err != nil {
		fmt.Fprintln(stderr, "changes:", err)
		return exitProblem
	}

	resolver := resolver{history: d.history(dir), accounts: d.accounts, stderr: stderr}
	pending := make([]changelog.Pending, 0, len(files))
	var rejected []error
	for _, file := range files {
		resolved, err := resolver.resolve(file)
		if err != nil {
			rejected = append(rejected, err)
			continue
		}
		pending = append(pending, resolved)
	}
	if reportProblems(stderr, rejected) {
		return exitProblem
	}

	compiled, err := changelog.Compile(pending, existing, version, date)
	if err != nil {
		fmt.Fprintln(stderr, "changes:", err)
		return exitProblem
	}
	data, err := changelog.MarshalReleases(compiled)
	if err != nil {
		fmt.Fprintln(stderr, "changes:", err)
		return exitProblem
	}
	if err := os.WriteFile(filepath.Join(dir, releasesFile), data, 0o644); err != nil {
		fmt.Fprintln(stderr, "changes:", err)
		return exitProblem
	}
	for _, file := range files {
		if err := os.Remove(filepath.Join(dir, file.path)); err != nil {
			fmt.Fprintln(stderr, "changes:", err)
			return exitProblem
		}
	}
	return exitOK
}

func runNotes(dir, version string, stdout, stderr io.Writer) int {
	releases, err := readReleases(dir)
	if err != nil {
		fmt.Fprintln(stderr, "changes:", err)
		return exitProblem
	}
	for _, release := range releases {
		if release.Version == version {
			fmt.Fprint(stdout, changelog.Notes(release))
			return exitOK
		}
	}
	fmt.Fprintf(stderr, "changes: no release %s in %s\n", version, releasesFile)
	return exitProblem
}

func readReleases(dir string) ([]changelog.Release, error) {
	data, err := os.ReadFile(filepath.Join(dir, releasesFile))
	if err != nil {
		return nil, fmt.Errorf("read releases: %w", err)
	}
	releases, err := changelog.ParseReleases(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", releasesFile, err)
	}
	return releases, nil
}

func reportProblems(stderr io.Writer, problems []error) bool {
	for _, problem := range problems {
		fmt.Fprintln(stderr, problem)
	}
	return len(problems) > 0
}
