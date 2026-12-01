package harness

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"time"
)

const maxLogLineBytes = 1 << 20

type PartMerge struct {
	Device   string
	Index    int
	Count    int
	Total    time.Duration
	HasTotal bool
}

type Merge struct {
	Device string
	Full   bool
}

func ParseMerges(r io.Reader) ([]Merge, error) {
	var merges []Merge
	err := scanMergedLines(r, func(line string) {
		if merge, ok := parseMerge(line); ok {
			merges = append(merges, merge)
		}
	})
	return merges, err
}

func MergesOf(merges []Merge, device string) []Merge {
	return slices.DeleteFunc(slices.Clone(merges), func(m Merge) bool { return m.Device != device })
}

func SlowestMerge(merges []PartMerge) (time.Duration, bool) {
	var slowest time.Duration
	var known bool
	for _, m := range merges {
		if m.HasTotal {
			slowest, known = max(slowest, m.Total), true
		}
	}
	return slowest, known
}

var (
	ansiEscape     = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	mergedLine     = regexp.MustCompile(`\bINF merged(?:\s|$)`)
	deviceField    = regexp.MustCompile(`(?:^|\s)device=("(?:[^"\\]|\\.)*"|\S+)`)
	partField      = regexp.MustCompile(`(?:^|\s)part=(\d+)(?:\s|$)`)
	partCountField = regexp.MustCompile(`(?:^|\s)parts=(\d+)(?:\s|$)`)
	totalField     = regexp.MustCompile(`(?:^|\s)total=(\d+(?:\.\d+)?)(?:\s|$)`)
	fullField      = regexp.MustCompile(`(?:^|\s)full=(true|false)(?:\s|$)`)
)

func ParsePartMerges(r io.Reader) ([]PartMerge, error) {
	var merges []PartMerge
	err := scanMergedLines(r, func(line string) {
		if merge, ok := parsePartMerge(line); ok {
			merges = append(merges, merge)
		}
	})
	return merges, err
}

func scanMergedLines(r io.Reader, visit func(line string)) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLogLineBytes)
	for scanner.Scan() {
		if line := ansiEscape.ReplaceAllString(scanner.Text(), ""); mergedLine.MatchString(line) {
			visit(line)
		}
	}
	return scanner.Err()
}

func parseMerge(line string) (Merge, bool) {
	match := fullField.FindStringSubmatch(line)
	if match == nil {
		return Merge{}, false
	}
	return Merge{Device: deviceOf(line), Full: match[1] == "true"}, true
}

func parsePartMerge(line string) (PartMerge, bool) {
	index, hasIndex := intField(partField, line)
	count, hasCount := intField(partCountField, line)
	if !hasIndex || !hasCount {
		return PartMerge{}, false
	}
	total, hasTotal := totalOf(line)
	return PartMerge{Device: deviceOf(line), Index: index, Count: count, Total: total, HasTotal: hasTotal}, true
}

func totalOf(line string) (time.Duration, bool) {
	match := totalField.FindStringSubmatch(line)
	if match == nil {
		return 0, false
	}
	millis, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0, false
	}
	return time.Duration(math.Round(millis * float64(time.Millisecond))), true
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

func (s *SyncServer) Merges() ([]Merge, error) {
	file, err := os.Open(s.LogPath)
	if err != nil {
		return nil, fmt.Errorf("read server log: %w", err)
	}
	defer file.Close()
	return ParseMerges(file)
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
	seen := make([]bool, count)
	for _, m := range merges {
		if m.Count != count {
			return 0, fmt.Errorf("part counts differ: %d and %d", count, m.Count)
		}
		if m.Index < 0 || m.Index >= count {
			return 0, fmt.Errorf("part index %d outside 0..%d", m.Index, count-1)
		}
		seen[m.Index] = true
	}
	for index, merged := range seen {
		if !merged {
			return 0, fmt.Errorf("part %d/%d was never merged", index, count)
		}
	}
	return count, nil
}

func PartMergesOf(merges []PartMerge, device string) []PartMerge {
	return slices.DeleteFunc(slices.Clone(merges), func(m PartMerge) bool { return m.Device != device })
}
