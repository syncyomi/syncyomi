package changelog

import (
	"fmt"
	"strings"
)

var noteGroups = []struct {
	changeType ChangeType
	heading    string
}{
	{TypeFeature, "New"},
	{TypeFix, "Fixed"},
	{TypeDocs, "Documentation"},
}

func Notes(release Release) string {
	var sections []string
	for _, group := range noteGroups {
		var lines []string
		for _, entry := range release.Entries {
			if entry.Type == group.changeType {
				lines = append(lines, "- "+noteLine(entry))
			}
		}
		if len(lines) > 0 {
			sections = append(sections, "### "+group.heading+"\n\n"+strings.Join(lines, "\n"))
		}
	}

	if len(sections) == 0 {
		return "No user-facing changes in this release.\n"
	}
	if thanks := thanksLine(release.Entries); thanks != "" {
		sections = append(sections, thanks)
	}
	return strings.Join(sections, "\n\n") + "\n"
}

func noteLine(entry Entry) string {
	var credit []string
	if entry.Author != "" {
		credit = append(credit, "by @"+entry.Author)
	}
	if entry.PR > 0 {
		credit = append(credit, fmt.Sprintf("in #%d", entry.PR))
	}
	if len(credit) == 0 {
		return entry.Text
	}
	return entry.Text + " (" + strings.Join(credit, " ") + ")"
}

func thanksLine(entries []Entry) string {
	var handles []string
	seen := map[string]bool{}
	for _, entry := range entries {
		key := strings.ToLower(entry.Author)
		if entry.Type == TypeInternal || entry.Author == "" || seen[key] {
			continue
		}
		seen[key] = true
		handles = append(handles, "@"+entry.Author)
	}
	if len(handles) == 0 {
		return ""
	}
	return "Thanks to " + strings.Join(handles, ", ") + " for this release."
}
