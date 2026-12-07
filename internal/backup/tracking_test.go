package backup

import (
	"bytes"
	"slices"
	"testing"
)

func TestTrackingKey_RoundTrips(t *testing.T) {
	key := TrackingKey("7|/m\x1fodd", 11)
	manga, tracker, ok := ParseTrackingKey(key)
	if !ok || manga != "7|/m\x1fodd" || tracker != 11 {
		t.Errorf("ParseTrackingKey(%q) = %q, %d, %v", key, manga, tracker, ok)
	}
}

func TestParseTrackingKey_Rejects(t *testing.T) {
	for name, key := range map[string]string{
		"an empty key":            "",
		"no separator":            "7|/m",
		"an empty manga key":      "\x1f3",
		"an empty tracker id":     "7|/m\x1f",
		"a word":                  "7|/m\x1fmal",
		"zero":                    "7|/m\x1f0",
		"a negative id":           "7|/m\x1f-3",
		"a signed id":             "7|/m\x1f+3",
		"a leading zero":          "7|/m\x1f03",
		"an id past 32 bits":      "7|/m\x1f2147483648",
		"whitespace":              "7|/m\x1f 3",
		"a fraction":              "7|/m\x1f3.0",
		"a trailing control byte": "7|/m\x1f3\x00",
	} {
		t.Run(name, func(t *testing.T) {
			if manga, tracker, ok := ParseTrackingKey(key); ok {
				t.Errorf("ParseTrackingKey(%q) = %q, %d, want it rejected", key, manga, tracker)
			}
		})
	}
}

func TestTrackerIDs(t *testing.T) {
	head := bytesField(2, "/m")
	tests := []struct {
		name    string
		payload []byte
		want    []int32
	}{
		{name: "each tracker once, in order", payload: slices.Concat(track(9, "a"), head, track(1, "b"), track(9, "c")), want: []int32{9, 1}},
		{name: "an entry without an id is tracker 0", payload: slices.Concat(head, trackWithoutID("x")), want: []int32{0}},
		{name: "no tracking", payload: head, want: nil},
		{name: "an entry that is not valid protobuf", payload: slices.Concat(track(1, "a"), []byte{0x92, 0x01, 0x01, 0x08}), want: nil},
		{name: "a payload cut off mid-field", payload: slices.Concat(track(1, "a"), head[:2]), want: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := TrackerIDs(tc.payload); !slices.Equal(got, tc.want) {
				t.Errorf("TrackerIDs = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWithoutTrackers(t *testing.T) {
	head, tail := bytesField(2, "/m"), varintField(109, 4)
	isOne := func(id int32) bool { return id == 1 }
	tests := []struct {
		name        string
		payload     []byte
		want        []byte
		wantDropped bool
	}{
		{name: "every entry of the tracker goes, the rest keeps its bytes and order", payload: slices.Concat(track(1, "a"), head, track(9, "b"), track(1, "c"), tail), want: slices.Concat(head, track(9, "b"), tail), wantDropped: true},
		{name: "a manga without the tracker is returned as it is", payload: slices.Concat(head, track(9, "b")), want: slices.Concat(head, track(9, "b"))},
		{name: "a manga without tracking is returned as it is", payload: head, want: head},
		{name: "a payload that is not valid protobuf is returned as it is", payload: slices.Concat(track(1, "a"), head[:2]), want: slices.Concat(track(1, "a"), head[:2])},
		{name: "a manga with an entry that cannot be read is returned as it is", payload: slices.Concat(track(1, "a"), varintField(18, 3)), want: slices.Concat(track(1, "a"), varintField(18, 3))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.payload)
			got, dropped := WithoutTrackers(tc.payload, isOne)
			if !bytes.Equal(got, tc.want) || dropped != tc.wantDropped {
				t.Errorf("WithoutTrackers = %x, %v, want %x, %v", got, dropped, tc.want, tc.wantDropped)
			}
			if !bytes.Equal(tc.payload, before) {
				t.Error("the input was modified")
			}
		})
	}
}

func FuzzWithoutTrackers(f *testing.F) {
	f.Add(slices.Concat(track(1, "a"), bytesField(2, "/m"), track(9, "b")))
	f.Add([]byte{0x92, 0x01, 0x01, 0x08})
	f.Add(slices.Concat(track(1, "a"), []byte{0x92, 0x01, 0x01, 0x30}))
	f.Add(slices.Concat(varintField(18, 3), groupField(18, varintField(1, 1))))
	f.Fuzz(func(t *testing.T, payload []byte) {
		ids := TrackerIDs(payload)
		got, dropped := WithoutTrackers(payload, func(id int32) bool { return id == 1 })
		if len(got) > len(payload) {
			t.Fatalf("result grew from %d to %d bytes", len(payload), len(got))
		}
		if dropped && slices.Contains(TrackerIDs(got), 1) {
			t.Fatalf("tracker 1 is still in %x", got)
		}
		if !dropped && !bytes.Equal(got, payload) {
			t.Fatalf("nothing was dropped but the payload changed")
		}
		if dropped != slices.Contains(ids, 1) {
			t.Fatalf("dropped = %v but the payload's trackers were %v", dropped, ids)
		}
	})
}

func TestLacksTracker(t *testing.T) {
	known := trackers(t, "1-5")
	tests := []struct {
		name   string
		upload []byte
		stored []byte
		want   bool
	}{
		{name: "a listed tracker only the server holds", upload: track(1, "a"), stored: slices.Concat(track(1, "a"), track(3, "b")), want: true},
		{name: "an unlisted tracker only the server holds", upload: track(1, "a"), stored: slices.Concat(track(1, "a"), track(9, "b"))},
		{name: "the same trackers on both sides", upload: slices.Concat(track(3, "x"), track(1, "y")), stored: slices.Concat(track(1, "a"), track(3, "b"))},
		{name: "no stored tracking", upload: track(1, "a"), stored: bytesField(2, "/m")},
		{name: "a stored entry without an id", upload: nil, stored: trackWithoutID("x")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := lacksTracker(tc.upload, tc.stored, known); got != tc.want {
				t.Errorf("lacksTracker = %v, want %v", got, tc.want)
			}
		})
	}
}
