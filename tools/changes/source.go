package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/changelog"
)

const (
	defaultRepository = "syncyomi/syncyomi"
	botAccountType    = "Bot"
	commandTimeout    = 30 * time.Second
)

var (
	repositoryPattern  = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	pullRequestPattern = regexp.MustCompile(`\(#(\d+)\)$`)
)

type commit struct {
	SHA     string
	Subject string
}

type history interface {
	AddedIn(path string) (commit, bool, error)
}

type account struct {
	Login string
	Type  string
}

type accountLookup interface {
	Account(sha string) (account, error)
}

type gitHistory struct{ dir string }

func (g gitHistory) AddedIn(path string) (commit, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "-C", g.dir, "log", "--diff-filter=A", "--format=%H%x00%s", "-1", "--", path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return commit{}, false, fmt.Errorf("git log %s: %w: %s", path, err, strings.TrimSpace(stderr.String()))
	}
	line := strings.TrimSpace(string(out))
	if line == "" {
		return commit{}, false, nil
	}
	sha, subject, _ := strings.Cut(line, "\x00")
	return commit{SHA: sha, Subject: subject}, true, nil
}

type ghAccounts struct{ repository string }

func ghArgs(repository, sha string) []string {
	return []string{"api", "repos/" + repository + "/commits/" + sha, "--jq", "[.author.login, .author.type] | @tsv"}
}

func (g ghAccounts) Account(sha string) (account, error) {
	gh, err := exec.LookPath("gh")
	if err != nil {
		return account{}, errors.New("gh is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, gh, ghArgs(g.repository, sha)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return account{}, fmt.Errorf("gh api: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return parseAccount(string(out)), nil
}

func parseAccount(output string) account {
	login, kind, _ := strings.Cut(strings.TrimRight(output, "\r\n"), "\t")
	return account{Login: login, Type: kind}
}

func repositoryFromEnv(value string) (string, error) {
	if value == "" {
		return defaultRepository, nil
	}
	if !repositoryPattern.MatchString(value) || strings.Contains(value, "..") {
		return "", fmt.Errorf("GITHUB_REPOSITORY %q is not owner/name", value)
	}
	return value, nil
}

func pullRequestNumber(subject string) int {
	match := pullRequestPattern.FindStringSubmatch(strings.TrimSpace(subject))
	if match == nil {
		return 0
	}
	number, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return number
}

type resolver struct {
	history  history
	accounts accountLookup
	stderr   io.Writer
}

func (r resolver) resolve(file pendingFile) changelog.Pending {
	pending := changelog.Pending{Change: file.change}

	missing := "author or PR"
	if pending.Author != "" {
		missing = "PR"
	}
	added, committed, err := r.history.AddedIn(file.path)
	if err != nil {
		r.warn(file, "no "+missing+" recorded: "+err.Error())
		return pending
	}
	if !committed {
		r.warn(file, "no "+missing+" recorded: no commit adds this file")
		return pending
	}
	pending.PR = pullRequestNumber(added.Subject)
	if pending.Author != "" {
		return pending
	}

	fetched, err := r.accounts.Account(added.SHA)
	switch {
	case err != nil:
		r.warn(file, "no author recorded: "+err.Error())
	case fetched.Type == botAccountType:
		r.warn(file, fmt.Sprintf("no author recorded: %s is a bot account; add an author line to the change file to credit a person", fetched.Login))
	case !changelog.ValidLogin(fetched.Login) || fetched.Login == "null":
		r.warn(file, fmt.Sprintf("no author recorded: commit %s has no usable GitHub login", added.SHA))
	default:
		pending.Author = fetched.Login
	}
	return pending
}

func (r resolver) warn(file pendingFile, reason string) {
	fmt.Fprintf(r.stderr, "warning: %s: %s\n", file.path, reason)
}
