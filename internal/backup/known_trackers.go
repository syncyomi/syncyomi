package backup

import (
	"fmt"
	"slices"
	"strings"

	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/encoding/protowire"
)

const (
	mangaTrackingField protowire.Number = 18
	trackerIDField     protowire.Number = 1
)

type TrackerSet struct {
	ids FieldSet
}

func (s *TrackerSet) Has(id int32) bool {
	return id > 0 && s.ids.Has(protowire.Number(id))
}

func ParseKnownTrackers(header string) (*TrackerSet, error) {
	if strings.Trim(header, headerSpace) == "" {
		return nil, fmt.Errorf("the header is empty")
	}
	ids, err := parseNumberSet(header, "tracker id")
	if err != nil {
		return nil, err
	}
	return &TrackerSet{ids: ids}, nil
}

type Known struct {
	Fields   KnownFields
	Trackers *TrackerSet
}

// Preserve changes upload in place; kept fields follow the upload's own and tracking moves behind them, which is valid because none of these messages has a oneof.
func (k Known) Preserve(upload, stored *merge.Item) {
	if stored == nil || stored.Deleted {
		return
	}
	var fields *FieldSet
	if set, declared := k.Fields[upload.Kind]; declared {
		fields = &set
	}
	trackers := k.Trackers
	if upload.Kind != merge.KindManga {
		trackers = nil
	}
	if fields == nil && trackers == nil {
		return
	}
	upload.Payload = completePayload(upload.Payload, stored.Payload, fields, trackers)
	if fields != nil && upload.Kind == merge.KindManga && len(upload.Refs) == 0 && !fields.Has(mangaCategoriesField) {
		upload.Refs = slices.Clone(stored.Refs)
	}
}

// completePayload returns the upload unchanged when either payload is not valid protobuf or the result would pass maxPreservedPayloadBytes.
func completePayload(upload, stored []byte, fields *FieldSet, trackers *TrackerSet) []byte {
	if !hasKeepCandidate(stored, fields, trackers) {
		return upload
	}
	up, ok := scanUpload(upload, trackers != nil)
	if !ok {
		return upload
	}
	var (
		keptFields     []byte
		storedTracking []trackingEntry
		keepsTracker   bool
	)
	for rest := stored; len(rest) > 0; {
		num, typ, n := protowire.ConsumeField(rest)
		if n < 0 {
			return upload
		}
		raw := rest[:n]
		rest = rest[n:]
		if trackers != nil && num == mangaTrackingField {
			id, ok := trackerIDOf(raw, typ)
			if !ok {
				return upload
			}
			storedTracking = append(storedTracking, trackingEntry{id: id, raw: raw})
			if _, carried := up.byTracker[id]; !carried && !trackers.Has(id) {
				keepsTracker = true
			}
			continue
		}
		if fields == nil {
			continue
		}
		if _, carried := up.numbers[num]; !carried && !fields.Has(num) {
			keptFields = append(keptFields, raw...)
		}
	}

	var merged []byte
	switch {
	case keepsTracker:
		merged = slices.Concat(up.withoutTracking, mergeTracking(storedTracking, up, trackers), keptFields)
	case len(keptFields) > 0:
		merged = slices.Concat(upload, keptFields)
	default:
		return upload
	}
	if len(merged) > maxPreservedPayloadBytes {
		return upload
	}
	return merged
}

func hasKeepCandidate(stored []byte, fields *FieldSet, trackers *TrackerSet) bool {
	for rest := stored; len(rest) > 0; {
		num, typ, n := protowire.ConsumeField(rest)
		if n < 0 {
			return false
		}
		raw := rest[:n]
		rest = rest[n:]
		if trackers != nil && num == mangaTrackingField {
			id, ok := trackerIDOf(raw, typ)
			if !ok {
				return false
			}
			if !trackers.Has(id) {
				return true
			}
			continue
		}
		if fields != nil && !fields.Has(num) {
			return true
		}
	}
	return false
}

type trackingEntry struct {
	id  int32
	raw []byte
}

type scannedUpload struct {
	numbers         map[protowire.Number]struct{}
	tracking        []trackingEntry
	byTracker       map[int32][][]byte
	withoutTracking []byte
}

func scanUpload(upload []byte, splitTracking bool) (scannedUpload, bool) {
	up := scannedUpload{numbers: map[protowire.Number]struct{}{}}
	for rest := upload; len(rest) > 0; {
		num, typ, n := protowire.ConsumeField(rest)
		if n < 0 {
			return scannedUpload{}, false
		}
		raw := rest[:n]
		rest = rest[n:]
		up.numbers[num] = struct{}{}
		if !splitTracking {
			continue
		}
		if num != mangaTrackingField {
			up.withoutTracking = append(up.withoutTracking, raw...)
			continue
		}
		id, ok := trackerIDOf(raw, typ)
		if !ok {
			return scannedUpload{}, false
		}
		if up.byTracker == nil {
			up.byTracker = map[int32][][]byte{}
		}
		up.tracking = append(up.tracking, trackingEntry{id: id, raw: raw})
		up.byTracker[id] = append(up.byTracker[id], raw)
	}
	return up, true
}

// trackerIDOf reads an entry with no tracker id as tracker 0, the value protobuf gives an absent field.
func trackerIDOf(field []byte, typ protowire.Type) (int32, bool) {
	if typ != protowire.BytesType {
		return 0, false
	}
	_, _, tagLen := protowire.ConsumeTag(field)
	entry, n := protowire.ConsumeBytes(field[tagLen:])
	if n < 0 {
		return 0, false
	}
	var id int32
	for len(entry) > 0 {
		num, typ, tagLen := protowire.ConsumeTag(entry)
		if tagLen < 0 {
			return 0, false
		}
		valueLen := protowire.ConsumeFieldValue(num, typ, entry[tagLen:])
		if valueLen < 0 {
			return 0, false
		}
		if num == trackerIDField && typ == protowire.VarintType {
			v, _ := protowire.ConsumeVarint(entry[tagLen:])
			id = int32(v)
		}
		entry = entry[tagLen+valueLen:]
	}
	return id, true
}

// mergeTracking keeps the stored order so a client sending back the same trackers produces the stored list again.
func mergeTracking(stored []trackingEntry, up scannedUpload, trackers *TrackerSet) []byte {
	var merged []byte
	placed := map[int32]struct{}{}
	for _, entry := range stored {
		uploaded, carried := up.byTracker[entry.id]
		switch {
		case !carried && !trackers.Has(entry.id):
			merged = append(merged, entry.raw...)
		case carried:
			if _, done := placed[entry.id]; done {
				continue
			}
			placed[entry.id] = struct{}{}
			for _, raw := range uploaded {
				merged = append(merged, raw...)
			}
		}
	}
	for _, entry := range up.tracking {
		if _, done := placed[entry.id]; !done {
			merged = append(merged, entry.raw...)
		}
	}
	return merged
}
