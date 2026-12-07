package backup

import (
	"slices"

	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/encoding/protowire"
)

type Known struct {
	Fields   KnownFields
	Trackers *TrackerSet
}

// Preserve changes upload in place; kept fields follow the upload's own and merged tracking sits between them, which is valid because none of these messages has a oneof.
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
	if !mergesPerTracker(upload, fields, trackers) {
		trackers = nil
	}
	perTracker := trackers != nil
	if !hasKeepCandidate(upload, stored, fields, perTracker) {
		return upload
	}
	up, ok := scanUpload(upload, fields != nil, perTracker)
	if !ok {
		return upload
	}
	keptFields, storedTracking, ok := scanStored(stored, up, fields, perTracker)
	if !ok {
		return upload
	}

	merged := upload
	if perTracker {
		merged = withMergedTracking(upload, up, storedTracking, trackers)
	}
	if len(keptFields) > 0 {
		merged = slices.Concat(merged, keptFields)
	}
	if len(merged) > maxPreservedPayloadBytes {
		return upload
	}
	return merged
}

func hasKeepCandidate(upload, stored []byte, fields *FieldSet, perTracker bool) bool {
	for rest := stored; len(rest) > 0; {
		num, _, n := protowire.ConsumeField(rest)
		if n < 0 {
			return false
		}
		rest = rest[n:]
		if perTracker && num == mangaTrackingField {
			return true
		}
		if fields != nil && !fields.Has(num) {
			return true
		}
	}
	return perTracker && carriesField(upload, mangaTrackingField)
}

func carriesField(payload []byte, want protowire.Number) bool {
	for rest := payload; len(rest) > 0; {
		num, _, n := protowire.ConsumeField(rest)
		if n < 0 {
			return false
		}
		if num == want {
			return true
		}
		rest = rest[n:]
	}
	return false
}

type scannedUpload struct {
	numbers         map[protowire.Number]struct{}
	tracking        []trackingEntry
	byTracker       map[int32][][]byte
	withoutTracking []byte
}

func scanUpload(upload []byte, collectNumbers, splitTracking bool) (scannedUpload, bool) {
	var up scannedUpload
	if collectNumbers {
		up.numbers = map[protowire.Number]struct{}{}
	}
	for rest := upload; len(rest) > 0; {
		num, typ, n := protowire.ConsumeField(rest)
		if n < 0 {
			return scannedUpload{}, false
		}
		raw := rest[:n]
		rest = rest[n:]
		if collectNumbers {
			up.numbers[num] = struct{}{}
		}
		if !splitTracking {
			continue
		}
		if num != mangaTrackingField {
			up.withoutTracking = append(up.withoutTracking, raw...)
			continue
		}
		if !up.addTracking(raw, typ) {
			return scannedUpload{}, false
		}
	}
	return up, true
}

func scanStored(stored []byte, up scannedUpload, fields *FieldSet, perTracker bool) (keptFields []byte, tracking []trackingEntry, ok bool) {
	for rest := stored; len(rest) > 0; {
		num, typ, n := protowire.ConsumeField(rest)
		if n < 0 {
			return nil, nil, false
		}
		raw := rest[:n]
		rest = rest[n:]
		if perTracker && num == mangaTrackingField {
			id, ok := trackerIDOf(raw, typ)
			if !ok {
				return nil, nil, false
			}
			tracking = append(tracking, trackingEntry{id: id, raw: raw})
			continue
		}
		if fields == nil {
			continue
		}
		if _, carried := up.numbers[num]; !carried && !fields.Has(num) {
			keptFields = append(keptFields, raw...)
		}
	}
	return keptFields, tracking, true
}
