package changelog

import (
	"errors"
	"fmt"
	"strings"
)

const MaxTextLength = 300

const (
	frontMatterFence = "---"
	byteOrderMark    = "\uFEFF"
)

type Change struct {
	Type   ChangeType
	Text   string
	Author string
}

func ParseChange(name string, content []byte) (Change, error) {
	change, err := parseChange(string(content))
	if err != nil {
		return Change{}, fmt.Errorf("%s: %w", name, err)
	}
	return change, nil
}

func parseChange(content string) (Change, error) {
	content = strings.TrimPrefix(content, byteOrderMark)
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if strings.TrimSpace(lines[0]) != frontMatterFence {
		return Change{}, fmt.Errorf("the file must start with a %q front matter block", frontMatterFence)
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == frontMatterFence {
			end = i
			break
		}
	}
	if end < 0 {
		return Change{}, fmt.Errorf("the front matter block is not closed with %q", frontMatterFence)
	}

	changeType, author, err := parseFrontMatter(lines[1:end])
	if err != nil {
		return Change{}, err
	}
	text, err := parseBody(lines[end+1:])
	if err != nil {
		return Change{}, err
	}
	return Change{Type: changeType, Text: text, Author: author}, nil
}

func parseFrontMatter(lines []string) (ChangeType, string, error) {
	seen := map[string]bool{}
	var changeType ChangeType
	var author string
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return "", "", fmt.Errorf("front matter line %q is not key: value", strings.TrimSpace(line))
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key != "type" && key != "author" {
			return "", "", fmt.Errorf("unknown key %q in the front matter", key)
		}
		if seen[key] {
			return "", "", fmt.Errorf("duplicate key %q in the front matter", key)
		}
		seen[key] = true
		if key == "type" {
			changeType = ChangeType(value)
			continue
		}
		parsed, err := parseAuthor(value)
		if err != nil {
			return "", "", err
		}
		author = parsed
	}

	if changeType == "" {
		return "", "", errors.New("missing type in the front matter (feature, fix, docs or internal)")
	}
	if !changeType.valid() {
		return "", "", fmt.Errorf("unknown type %q (feature, fix, docs or internal)", changeType)
	}
	return changeType, author, nil
}

func parseAuthor(value string) (string, error) {
	login := strings.TrimPrefix(value, "@")
	if login == "" {
		return "", errors.New("empty author in the front matter")
	}
	if !ValidLogin(login) {
		return "", fmt.Errorf("invalid author %q in the front matter: not a GitHub username", login)
	}
	return login, nil
}

func parseBody(lines []string) (string, error) {
	body := strings.TrimSpace(strings.Join(lines, "\n"))
	if body == "" {
		return "", errors.New("the text is empty")
	}

	paragraph := strings.Split(body, "\n")
	for i, line := range paragraph {
		line = strings.TrimSpace(line)
		if line == "" {
			return "", errors.New("the text must be one paragraph, found a blank line")
		}
		if err := validateLineStart(line); err != nil {
			return "", err
		}
		paragraph[i] = line
	}

	text := strings.Join(paragraph, " ")
	if err := validateText(text); err != nil {
		return "", err
	}
	return text, nil
}
