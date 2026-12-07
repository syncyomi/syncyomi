package backup

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/encoding/protowire"
)

type FieldSet struct {
	ranges []fieldRange
}

type fieldRange struct {
	first, last protowire.Number
}

func (s FieldSet) Has(num protowire.Number) bool {
	i, found := slices.BinarySearchFunc(s.ranges, num, func(r fieldRange, num protowire.Number) int {
		return cmp.Compare(r.first, num)
	})
	return found || i > 0 && num <= s.ranges[i-1].last
}

type KnownFields map[merge.Kind]FieldSet

// mangaCategoriesField is handled apart from the payload because a manga's categories are stored as refs, not in it.
const mangaCategoriesField protowire.Number = 17

var knownFieldKinds = []merge.Kind{merge.KindManga, merge.KindChapter, merge.KindHistory}

// requiredFields are the ones the server keys an item by and picks the winner from; left undeclared, a kept stored value would make an edit carry the old version.
var requiredFields = map[merge.Kind][]protowire.Number{
	merge.KindManga:   {1, 2, 106, 109},
	merge.KindChapter: {1, 11, 12},
	merge.KindHistory: {1, 2},
}

// maxPreservedPayloadBytes stops one item growing without bound when uploads keep carrying new undeclared fields.
const maxPreservedPayloadBytes = 1 << 20

func KnownFieldKinds() []string {
	kinds := make([]string, len(knownFieldKinds))
	for i, kind := range knownFieldKinds {
		kinds[i] = string(kind)
	}
	return kinds
}

const headerSpace = " \t"

func ParseKnownFields(header string) (KnownFields, error) {
	if strings.Trim(header, headerSpace) == "" {
		return nil, fmt.Errorf("the header is empty")
	}
	known := KnownFields{}
	for entry := range strings.SplitSeq(header, ";") {
		entry = strings.Trim(entry, headerSpace)
		if entry == "" {
			return nil, fmt.Errorf("an entry between ';' is empty")
		}
		name, list, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("%s has no '=' and field list", quoted(entry))
		}
		name = strings.Trim(name, headerSpace)
		kind := merge.Kind(name)
		required, supported := requiredFields[kind]
		if !supported {
			return nil, fmt.Errorf("unknown kind %s, want manga, chapter or history", quoted(name))
		}
		if _, dup := known[kind]; dup {
			return nil, fmt.Errorf("kind %s is listed twice", kind)
		}
		set, err := parseFieldSet(list)
		if err != nil {
			return nil, fmt.Errorf("kind %s: %w", kind, err)
		}
		for _, num := range required {
			if !set.Has(num) {
				return nil, fmt.Errorf("%s must list field %d, which the server reads", kind, num)
			}
		}
		known[kind] = set
	}
	return known, nil
}

func parseFieldSet(list string) (FieldSet, error) {
	var ranges []fieldRange
	for entry := range strings.SplitSeq(list, ",") {
		entry = strings.Trim(entry, headerSpace)
		if entry == "" {
			return FieldSet{}, fmt.Errorf("a field entry is empty")
		}
		r, ok := parseFieldRange(entry)
		if !ok {
			return FieldSet{}, fmt.Errorf("%s is not a field number or range between 1 and %d", quoted(entry), protowire.MaxValidNumber)
		}
		ranges = append(ranges, r)
	}
	slices.SortFunc(ranges, func(a, b fieldRange) int { return cmp.Compare(a.first, b.first) })
	merged := make([]fieldRange, 0, len(ranges))
	for _, r := range ranges {
		if n := len(merged); n > 0 && r.first <= merged[n-1].last {
			merged[n-1].last = max(merged[n-1].last, r.last)
			continue
		}
		merged = append(merged, r)
	}
	return FieldSet{ranges: merged}, nil
}

func parseFieldRange(entry string) (fieldRange, bool) {
	rawFirst, rawLast, isRange := strings.Cut(entry, "-")
	first, ok := parseFieldNumber(strings.Trim(rawFirst, headerSpace))
	if !ok {
		return fieldRange{}, false
	}
	if !isRange {
		return fieldRange{first, first}, true
	}
	last, ok := parseFieldNumber(strings.Trim(rawLast, headerSpace))
	if !ok || last < first {
		return fieldRange{}, false
	}
	return fieldRange{first, last}, true
}

func parseFieldNumber(s string) (protowire.Number, bool) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 10, 32)
	if err != nil || v < uint64(protowire.MinValidNumber) || v > uint64(protowire.MaxValidNumber) {
		return 0, false
	}
	return protowire.Number(v), true
}

const maxQuotedLen = 48

func quoted(s string) string {
	if len(s) > maxQuotedLen {
		return strconv.Quote(s[:maxQuotedLen]) + "..."
	}
	return strconv.Quote(s)
}

// Preserve changes upload in place; kept bytes are appended after the upload's own, which is valid because none of these messages has a oneof.
func (k KnownFields) Preserve(upload, stored *merge.Item) {
	known, declared := k[upload.Kind]
	if !declared || stored == nil || stored.Deleted {
		return
	}
	upload.Payload = preserveFields(upload.Payload, stored.Payload, known)
	if upload.Kind == merge.KindManga && len(upload.Refs) == 0 && !known.Has(mangaCategoriesField) {
		upload.Refs = slices.Clone(stored.Refs)
	}
}

// preserveFields returns the upload unchanged when either payload is not valid protobuf or the result would pass maxPreservedPayloadBytes.
func preserveFields(upload, stored []byte, known FieldSet) []byte {
	if !hasUndeclaredField(stored, known) {
		return upload
	}
	carried, ok := fieldNumbers(upload)
	if !ok {
		return upload
	}
	var kept []byte
	for rest := stored; len(rest) > 0; {
		num, _, n := protowire.ConsumeField(rest)
		if n < 0 {
			return upload
		}
		if _, inUpload := carried[num]; !inUpload && !known.Has(num) {
			kept = append(kept, rest[:n]...)
		}
		rest = rest[n:]
	}
	if len(kept) == 0 || len(upload)+len(kept) > maxPreservedPayloadBytes {
		return upload
	}
	return slices.Concat(upload, kept)
}

func hasUndeclaredField(payload []byte, known FieldSet) bool {
	for rest := payload; len(rest) > 0; {
		num, _, n := protowire.ConsumeField(rest)
		if n < 0 {
			return false
		}
		if !known.Has(num) {
			return true
		}
		rest = rest[n:]
	}
	return false
}

func fieldNumbers(payload []byte) (map[protowire.Number]struct{}, bool) {
	numbers := map[protowire.Number]struct{}{}
	for rest := payload; len(rest) > 0; {
		num, _, n := protowire.ConsumeField(rest)
		if n < 0 {
			return nil, false
		}
		numbers[num] = struct{}{}
		rest = rest[n:]
	}
	return numbers, true
}
