package harness

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
)

const maxLogLineBytes = 1 << 20

type PartMerge struct {
	Device string
	Index  int
	Count  int
}

var (
	ansiEscape     = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	mergedLine     = regexp.MustCompile(`\bINF merged(?:\s|$)`)
	deviceField    = regexp.MustCompile(`(?:^|\s)device=("(?:[^"\\]|\\.)*"|\S+)`)
	partField      = regexp.MustCompile(`(?:^|\s)part=(\d+)(?:\s|$)`)
	partCountField = regexp.MustCompile(`(?:^|\s)parts=(\d+)(?:\s|$)`)
)

func ParsePartMerges(r io.Reader) ([]PartMerge, error) {
	var merges []PartMerge
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLogLineBytes)
	for scanner.Scan() {
		if merge, ok := parsePartMerge(ansiEscape.ReplaceAllString(scanner.Text(), "")); ok {
			merges = append(merges, merge)
		}
	}
	return merges, scanner.Err()
}

func parsePartMerge(line string) (PartMerge, bool) {
	if !mergedLine.MatchString(line) {
		return PartMerge{}, false
	}
	index, hasIndex := intField(partField, line)
	count, hasCount := intField(partCountField, line)
	if !hasIndex || !hasCount {
		return PartMerge{}, false
	}
	return PartMerge{Device: deviceOf(line), Index: index, Count: count}, true
}

func intField(re *regexp.Regexp, line string) (int, bool) {
	match := re.FindStringSubmatch(line)
	if match == nil {
		return 0, false
	}
	n, err := strconv.Atoi(match[1])
	return n, err == nil
}

func deviceOf(line string) string {
	match := deviceField.FindStringSubmatch(line)
	if match == nil {
		return ""
	}
	if unquoted, err := strconv.Unquote(match[1]); err == nil {
		return unquoted
	}
	return match[1]
}

func (s *SyncServer) PartMerges() ([]PartMerge, error) {
	file, err := os.Open(s.LogPath)
	if err != nil {
		return nil, fmt.Errorf("read server log: %w", err)
	}
	defer file.Close()
	return ParsePartMerges(file)
}

func PartCoverage(merges []PartMerge) (int, error) {
	if len(merges) == 0 {
		return 0, fmt.Errorf("no part merges")
	}
	count := merges[0].Count
	seen := make([]int, count)
	for _, m := range merges {
		if m.Count != count {
			return 0, fmt.Errorf("part counts differ: %d and %d", count, m.Count)
		}
		if m.Index < 0 || m.Index >= count {
			return 0, fmt.Errorf("part index %d outside 0..%d", m.Index, count-1)
		}
		seen[m.Index]++
	}
	for index, times := range seen {
		if times != 1 {
			return 0, fmt.Errorf("part %d/%d was merged %d times, want once (indices %v)", index, count, times, indices(merges))
		}
	}
	return count, nil
}

func indices(merges []PartMerge) []int {
	out := make([]int, len(merges))
	for i, m := range merges {
		out[i] = m.Index
	}
	slices.Sort(out)
	return out
}
