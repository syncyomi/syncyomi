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

// unstatedTracking is what a manga upload is taken to declare when no header names manga: every field except the tracking list, which protobuf cannot tell empty from absent.
var unstatedTracking = FieldSet{ranges: []fieldRange{
	{protowire.MinValidNumber, mangaTrackingField - 1},
	{mangaTrackingField + 1, protowire.MaxValidNumber},
}}

// Preserve changes upload in place; kept fields follow the upload's own and merged tracking sits between them, which is valid because none of these messages has a oneof.
func (k Known) Preserve(upload, stored *merge.Item) (lacksListedTracker bool) {
	if stored == nil || stored.Deleted {
		return false
	}
	var declared *FieldSet
	if set, ok := k.Fields[upload.Kind]; ok {
		declared = &set
	}
	if upload.Kind != merge.KindManga {
		if declared != nil {
			upload.Payload = completePayload(upload.Payload, stored.Payload, declared, nil)
		}
		return false
	}
	lacksListedTracker = k.Trackers != nil && lacksTracker(upload.Payload, stored.Payload, k.Trackers)
	fields := declared
	if declared == nil && k.Trackers == nil {
		fields = &unstatedTracking
	}
	upload.Payload = completePayload(upload.Payload, stored.Payload, fields, k.Trackers)
	if len(upload.Refs) == 0 && (declared == nil || !declared.Has(mangaCategoriesField)) {
		upload.Refs = slices.Clone(stored.Refs)
	}
	return lacksListedTracker
}

// completePayload returns the upload unchanged when either payload is not valid protobuf or the result would pass maxPreservedPayloadBytes.
func completePayload(upload, stored []byte, fields *FieldSet, trackers *TrackerSet) []byte {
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
		merged = withMergedTracking(upload, up, storedTracking)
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
