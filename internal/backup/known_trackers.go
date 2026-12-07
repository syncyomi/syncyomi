package backup

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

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
	return s != nil && id > 0 && s.ids.Has(protowire.Number(id))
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

// mergesPerTracker is false for a client that lists its fields without tracking and uploads none: that client says nothing about tracking, so the stored list is kept whole instead of being read as an unlink.
func mergesPerTracker(upload []byte, fields *FieldSet, trackers *TrackerSet) bool {
	if trackers == nil {
		return false
	}
	return fields == nil || fields.Has(mangaTrackingField) || carriesField(upload, mangaTrackingField)
}

type trackingEntry struct {
	id  int32
	raw []byte
}

func (up *scannedUpload) addTracking(raw []byte, typ protowire.Type) bool {
	id, ok := trackerIDOf(raw, typ)
	if !ok {
		return false
	}
	if up.byTracker == nil {
		up.byTracker = map[int32][][]byte{}
	}
	up.tracking = append(up.tracking, trackingEntry{id: id, raw: raw})
	up.byTracker[id] = append(up.byTracker[id], raw)
	return true
}

// trackerIDOf reads an entry with no tracker id as tracker 0, the value protobuf gives an absent field, and cuts the varint to 32 bits as protobuf does for an int32.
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

func withMergedTracking(upload []byte, up scannedUpload, stored []trackingEntry, trackers *TrackerSet) []byte {
	tracking := mergeTracking(stored, up, trackers)
	if bytes.Equal(tracking, up.trackingBytes()) {
		return upload
	}
	return slices.Concat(up.withoutTracking, tracking)
}

func (up scannedUpload) trackingBytes() []byte {
	var raw []byte
	for _, entry := range up.tracking {
		raw = append(raw, entry.raw...)
	}
	return raw
}

// mergeTracking keeps the stored order and places entries sharing a tracker id together, so sending the same trackers again produces the stored list again.
func mergeTracking(stored []trackingEntry, up scannedUpload, trackers *TrackerSet) []byte {
	var merged []byte
	placed := map[int32]struct{}{}
	placeUploaded := func(id int32) {
		if _, done := placed[id]; done {
			return
		}
		placed[id] = struct{}{}
		for _, raw := range up.byTracker[id] {
			merged = append(merged, raw...)
		}
	}
	for _, entry := range stored {
		if _, carried := up.byTracker[entry.id]; carried {
			placeUploaded(entry.id)
		} else if !trackers.Has(entry.id) {
			merged = append(merged, entry.raw...)
		}
	}
	for _, entry := range up.tracking {
		placeUploaded(entry.id)
	}
	return merged
}
