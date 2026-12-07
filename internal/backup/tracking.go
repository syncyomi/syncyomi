package backup

import (
	"strconv"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

func TrackingKey(mangaKey string, tracker int32) string {
	return mangaKey + keySep + strconv.FormatInt(int64(tracker), 10)
}

func ParseTrackingKey(key string) (mangaKey string, tracker int32, ok bool) {
	i := strings.LastIndex(key, keySep)
	if i <= 0 {
		return "", 0, false
	}
	id, err := strconv.ParseInt(key[i+len(keySep):], 10, 32)
	if err != nil || id <= 0 || TrackingKey(key[:i], int32(id)) != key {
		return "", 0, false
	}
	return key[:i], int32(id), true
}

func TrackerIDs(mangaPayload []byte) []int32 {
	var ids []int32
	seen := map[int32]struct{}{}
	for rest := mangaPayload; len(rest) > 0; {
		num, typ, n := protowire.ConsumeField(rest)
		if n < 0 {
			return nil
		}
		raw := rest[:n]
		rest = rest[n:]
		if num != mangaTrackingField {
			continue
		}
		id, ok := trackerIDOf(raw, typ)
		if !ok {
			return nil
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	return ids
}

// WithoutTrackers changes nothing when the manga or one of its tracking entries is not valid protobuf, so an unlink of such a manga is acknowledged and not applied.
func WithoutTrackers(mangaPayload []byte, drop func(tracker int32) bool) ([]byte, bool) {
	var kept []byte
	dropped := false
	for rest := mangaPayload; len(rest) > 0; {
		num, typ, n := protowire.ConsumeField(rest)
		if n < 0 {
			return mangaPayload, false
		}
		raw := rest[:n]
		rest = rest[n:]
		if num == mangaTrackingField {
			id, ok := trackerIDOf(raw, typ)
			if !ok {
				return mangaPayload, false
			}
			if drop(id) {
				dropped = true
				continue
			}
		}
		kept = append(kept, raw...)
	}
	if !dropped {
		return mangaPayload, false
	}
	return kept, true
}

func lacksTracker(upload, stored []byte, trackers *TrackerSet) bool {
	var carried map[int32]struct{}
	for _, id := range TrackerIDs(stored) {
		if !trackers.Has(id) {
			continue
		}
		if carried == nil {
			carried = map[int32]struct{}{}
			for _, uploaded := range TrackerIDs(upload) {
				carried[uploaded] = struct{}{}
			}
		}
		if _, ok := carried[id]; !ok {
			return true
		}
	}
	return false
}
