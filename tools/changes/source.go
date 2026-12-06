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
	commandTimeout    = 30 * time.Second
)

var (
	repositoryPattern  = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	loginPattern       = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$`)
	pullRequestPattern = regexp.MustCompile(`\(#(\d+)\)$`)
)

type commit struct {
	SHA     string
	Subject string
}

type history interface {
	AddedIn(path string) (commit, bool, error)
}

type loginLookup interface {
	Login(sha string) (string, error)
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

type ghLogins struct{ repository string }

func ghArgs(repository, sha string) []string {
	return []string{"api", "repos/" + repository + "/commits/" + sha, "--jq", ".author.login"}
}

func (g ghLogins) Login(sha string) (string, error) {
	gh, err := exec.LookPath("gh")
	if err != nil {
		return "", errors.New("gh is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, gh, ghArgs(g.repository, sha)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("gh api: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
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
	history history
	logins  loginLookup
	stderr  io.Writer
}

func (r resolver) resolve(file pendingFile) changelog.Pending {
	pending := changelog.Pending{Change: file.change}

	added, found, err := r.history.AddedIn(file.path)
	if err != nil {
		r.warn(file, "no author or PR recorded: "+err.Error())
		return pending
	}
	if !found {
		r.warn(file, "no author or PR recorded: no commit adds this file")
		return pending
	}
	pending.PR = pullRequestNumber(added.Subject)

	login, err := r.logins.Login(added.SHA)
	switch {
	case err != nil:
		r.warn(file, "no author recorded: "+err.Error())
	case !loginPattern.MatchString(login) || login == "null":
		r.warn(file, fmt.Sprintf("no author recorded: commit %s has no usable GitHub login", added.SHA))
	default:
		pending.Author = login
	}
	return pending
}

func (r resolver) warn(file pendingFile, reason string) {
	fmt.Fprintf(r.stderr, "warning: %s: %s\n", file.path, reason)
}
