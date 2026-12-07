package backup

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func TestParseKnownTrackers_Accepts(t *testing.T) {
	tests := []struct {
		name   string
		header string
		has    []int32
		hasNot []int32
	}{
		{name: "ranges and single ids", header: "1-5,7,11", has: []int32{1, 3, 5, 7, 11}, hasNot: []int32{6, 8, 9, 10, 12, 60}},
		{name: "one id", header: "9", has: []int32{9}, hasNot: []int32{8, 10}},
		{name: "whitespace around the separators", header: " 1 - 5 ,\t7 ", has: []int32{1, 5, 7}, hasNot: []int32{6}},
		{name: "ids listed twice and overlapping", header: "7,1-3,2-5,7", has: []int32{1, 5, 7}, hasNot: []int32{6}},
		{name: "the largest id the parser takes", header: "536870911", has: []int32{536870911}, hasNot: []int32{536870910}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			known, err := ParseKnownTrackers(tc.header)
			if err != nil {
				t.Fatalf("ParseKnownTrackers(%q): %v", tc.header, err)
			}
			for _, id := range tc.has {
				if !known.Has(id) {
					t.Errorf("tracker %d not declared, want declared", id)
				}
			}
			for _, id := range append(tc.hasNot, 0, -1) {
				if known.Has(id) {
					t.Errorf("tracker %d declared, want not declared", id)
				}
			}
		})
	}
}

func TestParseKnownTrackers_Rejects(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "an empty header", header: "", want: "empty"},
		{name: "only whitespace", header: " \t", want: "empty"},
		{name: "an empty entry", header: "1,,2", want: "empty"},
		{name: "a trailing comma", header: "1,2,", want: "empty"},
		{name: "a word", header: "1,anilist", want: `"anilist" is not a tracker id`},
		{name: "tracker id zero", header: "0-5", want: `"0-5"`},
		{name: "a negative id", header: "-1", want: `"-1"`},
		{name: "a signed id", header: "+1", want: `"+1"`},
		{name: "a descending range", header: "5-1", want: `"5-1"`},
		{name: "an open range", header: "1-", want: `"1-"`},
		{name: "an id past the limit", header: "536870912", want: `"536870912"`},
		{name: "an id that overflows", header: "99999999999999999999999999", want: "99999999999999999999999999"},
		{name: "the known fields syntax", header: "manga=1-5", want: `"manga=1-5"`},
		{name: "a semicolon separator", header: "1;2", want: `"1;2"`},
		{name: "a control character", header: "1,2\x00", want: "tracker id"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			known, err := ParseKnownTrackers(tc.header)
			if err == nil {
				t.Fatalf("ParseKnownTrackers(%q) accepted, want an error", tc.header)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to name %s", err, tc.want)
			}
			if known != nil {
				t.Error("a set was returned alongside the error")
			}
		})
	}
}

func TestTrackingField_IsTheMangasTrackingList(t *testing.T) {
	manga := (&pb.BackupManga{}).ProtoReflect().Descriptor().Fields().ByNumber(mangaTrackingField)
	if manga == nil || manga.Name() != "tracking" || !manga.IsList() {
		t.Fatalf("manga field %d = %v, want the repeated tracking field", mangaTrackingField, manga)
	}
	id := manga.Message().Fields().ByNumber(trackerIDField)
	if id == nil || id.Name() != "sync_id" {
		t.Errorf("tracking field %d = %v, want sync_id", trackerIDField, id)
	}
}

func track(id int64, title string) []byte {
	entry := slices.Concat(varintField(1, uint64(id)), bytesField(5, title))
	return protowire.AppendBytes(protowire.AppendTag(nil, 18, protowire.BytesType), entry)
}

func trackWithoutID(title string) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, 18, protowire.BytesType), bytesField(5, title))
}

func trackers(t *testing.T, header string) *TrackerSet {
	t.Helper()
	known, err := ParseKnownTrackers(header)
	if err != nil {
		t.Fatalf("ParseKnownTrackers(%q): %v", header, err)
	}
	return known
}

func TestCompletePayload_MergesTrackingOneTrackerAtATime(t *testing.T) {
	head := slices.Concat(varintField(1, 7), bytesField(2, "/m"))
	tail := varintField(109, 4)
	badEntry := protowire.AppendBytes(protowire.AppendTag(nil, 18, protowire.BytesType), []byte{0x08})

	tests := []struct {
		name   string
		upload []byte
		stored []byte
		fields string
		want   []byte
	}{
		{
			name:   "a known tracker is taken from the upload, an unknown one kept, a new one added",
			upload: slices.Concat(head, track(1, "new"), track(2, "added"), tail),
			stored: slices.Concat(head, track(1, "old"), track(9, "phone only")),
			want:   slices.Concat(head, tail, track(1, "new"), track(9, "phone only"), track(2, "added")),
		},
		{
			name:   "a known tracker the upload leaves out is kept",
			upload: slices.Concat(head, track(2, "from the upload"), tail),
			stored: slices.Concat(head, track(1, "left out, kept"), track(2, "old"), track(9, "phone only")),
			want:   slices.Concat(head, tail, track(1, "left out, kept"), track(2, "from the upload"), track(9, "phone only")),
		},
		{
			name:   "an upload without tracking keeps every stored tracker",
			upload: slices.Concat(head, tail),
			stored: slices.Concat(head, track(1, "a"), track(9, "phone only"), track(3, "b"), track(60, "also unknown")),
			want:   slices.Concat(head, tail, track(1, "a"), track(9, "phone only"), track(3, "b"), track(60, "also unknown")),
		},
		{
			name:   "the stored order is kept so an unchanged list stays unchanged",
			upload: slices.Concat(head, track(1, "same"), track(2, "same"), tail),
			stored: slices.Concat(track(9, "phone only"), head, track(2, "same"), track(1, "same")),
			want:   slices.Concat(head, tail, track(9, "phone only"), track(2, "same"), track(1, "same")),
		},
		{
			name:   "an unknown tracker the upload carries replaces the stored entry",
			upload: slices.Concat(head, track(9, "from the upload")),
			stored: slices.Concat(head, track(9, "stored"), track(8, "phone only")),
			want:   slices.Concat(head, track(9, "from the upload"), track(8, "phone only")),
		},
		{
			name:   "an upload listing the stored trackers in another order takes the stored order",
			upload: slices.Concat(head, track(2, "b"), tail, track(1, "a")),
			stored: slices.Concat(head, track(1, "old"), track(2, "old"), track(3, "left out, kept")),
			want:   slices.Concat(head, tail, track(1, "a"), track(2, "b"), track(3, "left out, kept")),
		},
		{
			name:   "an upload in the stored order with nothing to keep is left untouched",
			upload: slices.Concat(head, track(1, "a"), tail, track(2, "b")),
			stored: slices.Concat(head, track(1, "old"), track(2, "old")),
			want:   slices.Concat(head, track(1, "a"), tail, track(2, "b")),
		},
		{
			name:   "an upload repeating a new tracker id apart has its entries placed together",
			upload: slices.Concat(head, track(1, "a1"), track(2, "b"), track(1, "a2")),
			stored: slices.Concat(head, track(9, "phone only")),
			want:   slices.Concat(head, track(9, "phone only"), track(1, "a1"), track(1, "a2"), track(2, "b")),
		},
		{
			name:   "an upload repeating a tracker id apart is grouped even when nothing is stored for it",
			upload: slices.Concat(head, track(1, "a1"), track(2, "b"), track(1, "a2")),
			stored: head,
			want:   slices.Concat(head, track(1, "a1"), track(1, "a2"), track(2, "b")),
		},
		{
			name:   "a stored payload without tracking leaves the upload untouched",
			upload: slices.Concat(head, track(1, "a")),
			stored: head,
			want:   slices.Concat(head, track(1, "a")),
		},
		{
			name:   "a stored entry with tracker id zero is kept",
			upload: slices.Concat(head, track(1, "a")),
			stored: slices.Concat(head, track(0, "zero")),
			want:   slices.Concat(head, track(0, "zero"), track(1, "a")),
		},
		{
			name:   "a stored entry without a tracker id is kept",
			upload: slices.Concat(head, track(1, "a")),
			stored: slices.Concat(head, trackWithoutID("no id")),
			want:   slices.Concat(head, trackWithoutID("no id"), track(1, "a")),
		},
		{
			name:   "an uploaded entry without a tracker id replaces the stored ones without an id",
			upload: slices.Concat(head, trackWithoutID("uploaded")),
			stored: slices.Concat(head, track(0, "zero"), trackWithoutID("no id"), track(9, "phone only")),
			want:   slices.Concat(head, trackWithoutID("uploaded"), track(9, "phone only")),
		},
		{
			name:   "a stored entry with a negative tracker id is kept",
			upload: slices.Concat(head, track(1, "a")),
			stored: slices.Concat(head, track(-4, "negative")),
			want:   slices.Concat(head, track(-4, "negative"), track(1, "a")),
		},
		{
			name:   "stored entries sharing an unknown tracker id are all kept, once each",
			upload: slices.Concat(head, track(1, "a")),
			stored: slices.Concat(head, track(9, "first"), track(1, "old"), track(9, "second")),
			want:   slices.Concat(head, track(9, "first"), track(1, "a"), track(9, "second")),
		},
		{
			name:   "stored entries sharing a known tracker id are replaced by the upload's one entry",
			upload: slices.Concat(head, track(1, "a")),
			stored: slices.Concat(head, track(1, "first"), track(9, "phone only"), track(1, "second")),
			want:   slices.Concat(head, track(1, "a"), track(9, "phone only")),
		},
		{
			name:   "uploaded entries sharing a tracker id all stay, once each",
			upload: slices.Concat(head, track(1, "a"), track(2, "b"), track(1, "c")),
			stored: slices.Concat(head, track(9, "phone only"), track(1, "old")),
			want:   slices.Concat(head, track(9, "phone only"), track(1, "a"), track(1, "c"), track(2, "b")),
		},
		{
			name:   "a stored tracking entry that is not valid protobuf keeps nothing",
			upload: slices.Concat(head, track(1, "a")),
			stored: slices.Concat(head, track(9, "phone only"), badEntry),
			want:   slices.Concat(head, track(1, "a")),
		},
		{
			name:   "a stored tracking field of the wrong wire type keeps nothing",
			upload: slices.Concat(head, track(1, "a")),
			stored: slices.Concat(head, track(9, "phone only"), varintField(18, 3)),
			want:   slices.Concat(head, track(1, "a")),
		},
		{
			name:   "a stored payload cut off mid-field keeps nothing",
			upload: slices.Concat(head, track(1, "a")),
			stored: slices.Concat(track(9, "phone only"), bytesField(2, "/m")[:3]),
			want:   slices.Concat(head, track(1, "a")),
		},
		{
			name:   "an uploaded tracking entry that is not valid protobuf is passed through",
			upload: slices.Concat(head, badEntry),
			stored: slices.Concat(head, track(9, "phone only")),
			want:   slices.Concat(head, badEntry),
		},
		{
			name:   "an upload that cannot be read is passed through",
			upload: []byte{0x0a, 0x05, 'x'},
			stored: slices.Concat(head, track(9, "phone only")),
			want:   []byte{0x0a, 0x05, 'x'},
		},
		{
			name:   "with known fields that list tracking the result is the same",
			upload: slices.Concat(head, track(1, "new"), tail),
			stored: slices.Concat(head, track(1, "old"), track(9, "phone only"), bytesField(110, "notes")),
			fields: "1,2,18,109",
			want:   slices.Concat(head, tail, track(1, "new"), track(9, "phone only"), bytesField(110, "notes")),
		},
		{
			name:   "with known fields that leave tracking out the result is the same",
			upload: slices.Concat(head, track(1, "new"), tail),
			stored: slices.Concat(head, track(1, "old"), track(9, "phone only"), bytesField(110, "notes")),
			fields: "1,2,109",
			want:   slices.Concat(head, tail, track(1, "new"), track(9, "phone only"), bytesField(110, "notes")),
		},
		{
			name:   "known fields that leave tracking out and an upload without tracking keep the stored list whole",
			upload: slices.Concat(head, tail),
			stored: slices.Concat(head, track(1, "not unlinked"), track(9, "phone only"), bytesField(110, "notes")),
			fields: "1,2,109",
			want:   slices.Concat(head, tail, track(1, "not unlinked"), track(9, "phone only"), bytesField(110, "notes")),
		},
		{
			name:   "known fields that list tracking and an upload without tracking still keep every stored tracker",
			upload: slices.Concat(head, tail),
			stored: slices.Concat(head, track(1, "kept"), track(9, "phone only"), bytesField(110, "notes")),
			fields: "1,2,18,109",
			want:   slices.Concat(head, tail, track(1, "kept"), track(9, "phone only"), bytesField(110, "notes")),
		},
		{
			name:   "with known fields and no tracker to keep only the fields are added",
			upload: slices.Concat(head, track(1, "new"), tail),
			stored: slices.Concat(head, track(1, "old"), bytesField(110, "notes")),
			fields: "1,2,109",
			want:   slices.Concat(head, track(1, "new"), tail, bytesField(110, "notes")),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var fields *FieldSet
			if tc.fields != "" {
				set := fieldSet(t, tc.fields)
				fields = &set
			}
			uploadBefore, storedBefore := slices.Clone(tc.upload), slices.Clone(tc.stored)

			got := completePayload(tc.upload, tc.stored, fields, trackers(t, "1-5"))

			if !bytes.Equal(got, tc.want) {
				t.Errorf("merged = %x\n  want  %x", got, tc.want)
			}
			if !bytes.Equal(tc.upload, uploadBefore) || !bytes.Equal(tc.stored, storedBefore) {
				t.Error("an input slice was modified")
			}
			if again := completePayload(tc.upload, got, fields, trackers(t, "1-5")); !bytes.Equal(again, got) {
				t.Errorf("the same upload against the result = %x, want it unchanged %x", again, got)
			}
		})
	}
}

func TestCompletePayload_WithoutKnownTrackersFollowsTheFieldsRuleForTracking(t *testing.T) {
	head := slices.Concat(varintField(1, 7), bytesField(2, "/m"))
	stored := slices.Concat(head, track(1, "old"), track(9, "phone only"))
	listed, unlisted := fieldSet(t, "1,2,18"), fieldSet(t, "1,2")

	if got := completePayload(head, stored, &listed, nil); !bytes.Equal(got, head) {
		t.Errorf("tracking listed and left out = %x, want it cleared: %x", got, head)
	}
	if got, want := completePayload(head, stored, &unlisted, nil), slices.Concat(head, track(1, "old"), track(9, "phone only")); !bytes.Equal(got, want) {
		t.Errorf("tracking not listed and left out = %x, want the stored block %x", got, want)
	}
	upload := slices.Concat(head, track(1, "new"))
	if got := completePayload(upload, stored, &unlisted, nil); !bytes.Equal(got, upload) {
		t.Errorf("tracking not listed but uploaded = %x, want the upload's block alone %x", got, upload)
	}
}

func TestCompletePayload_APayloadPastTheSizeCapKeepsNothing(t *testing.T) {
	upload := slices.Concat(varintField(1, 7), track(1, "a"))
	overhead := len(track(9, strings.Repeat("x", maxPreservedPayloadBytes))) - maxPreservedPayloadBytes
	fits := track(9, strings.Repeat("x", maxPreservedPayloadBytes-len(upload)-overhead))
	tooBig := track(9, strings.Repeat("x", maxPreservedPayloadBytes-len(upload)-overhead+1))

	if got := completePayload(upload, fits, nil, trackers(t, "1-5")); len(got) != maxPreservedPayloadBytes {
		t.Errorf("merged = %d bytes, want the stored tracker kept at exactly the cap of %d", len(got), maxPreservedPayloadBytes)
	}
	if got := completePayload(upload, tooBig, nil, trackers(t, "1-5")); !bytes.Equal(got, upload) {
		t.Errorf("merged = %d bytes, want the upload unchanged (%d bytes) one byte past the cap", len(got), len(upload))
	}
}

func TestCompletePayload_AllocatesNothingForAMangaWithoutTracking(t *testing.T) {
	known := trackers(t, "1-5")
	upload := slices.Concat(varintField(1, 7), bytesField(2, "/m"), varintField(109, 2))
	stored := slices.Concat(varintField(1, 7), bytesField(2, "/m"), bytesField(110, "notes"))

	allocs := testing.AllocsPerRun(100, func() { completePayload(upload, stored, nil, known) })

	if allocs != 0 {
		t.Errorf("allocations = %v, want 0 when neither copy has tracking", allocs)
	}
}

func FuzzCompletePayload(f *testing.F) {
	head := slices.Concat(varintField(1, 7), bytesField(2, "/m"))
	f.Add(slices.Concat(head, track(1, "new"), track(2, "added")), slices.Concat(head, track(1, "old"), track(9, "phone only")), true)
	f.Add(head, slices.Concat(track(9, "a"), track(9, "b"), track(0, "zero"), trackWithoutID("none")), false)
	f.Add(slices.Concat(head, track(1, "a"), track(1, "b")), slices.Concat(head, track(-4, "negative"), bytesField(110, "notes")), true)
	f.Add([]byte{0x0a, 0x05, 'x'}, []byte{0x92, 0x01, 0x01, 0x08}, true)
	f.Add(slices.Concat(head, track(1, "a1"), track(2, "b"), track(1, "a2")), slices.Concat(track(2, "old"), track(9, "x"), track(1, "old")), false)
	f.Add(slices.Concat(head, varintField(18, 3)), slices.Concat(groupField(18, varintField(1, 9)), track(9, "x")), false)
	known, err := ParseKnownTrackers("1-5")
	if err != nil {
		f.Fatal(err)
	}
	fields, err := parseFieldSet("1,2")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, upload, stored []byte, withFields bool) {
		var declared *FieldSet
		if withFields {
			declared = &fields
		}
		got := completePayload(upload, stored, declared, known)
		if len(got) > len(upload)+len(stored) {
			t.Fatalf("merged is %d bytes, more than both inputs together", len(got))
		}
		if bytes.Equal(got, upload) {
			return
		}
		if _, ok := fieldNumbers(got); !ok {
			t.Fatalf("merged %x is not valid protobuf", got)
		}
		if again := completePayload(upload, got, declared, known); !bytes.Equal(again, got) {
			t.Fatalf("the same upload against the result changed it: %x to %x", got, again)
		}
	})
}

func TestKnownPreserve_Trackers(t *testing.T) {
	known := Known{Trackers: trackers(t, "1-5")}
	stored := func() *merge.Item {
		return &merge.Item{Kind: merge.KindManga, Key: "1|/m", Refs: []string{"uid:5"}, Payload: slices.Concat(varintField(1, 1), track(1, "old"), track(9, "phone only"), bytesField(110, "notes"))}
	}
	uploaded := func() *merge.Item {
		return &merge.Item{Kind: merge.KindManga, Key: "1|/m", Payload: slices.Concat(varintField(1, 1), track(1, "new"))}
	}

	t.Run("a stored live manga gives the trackers the client does not know", func(t *testing.T) {
		up := uploaded()
		known.Preserve(up, stored())
		if want := slices.Concat(varintField(1, 1), track(1, "new"), track(9, "phone only")); !bytes.Equal(up.Payload, want) {
			t.Errorf("payload = %x, want %x", up.Payload, want)
		}
	})
	t.Run("without known fields the other fields are not kept but the unstated categories are", func(t *testing.T) {
		up := uploaded()
		known.Preserve(up, stored())
		if len(rawFieldOf(up.Payload, 110)) != 0 || !slices.Equal(up.Refs, []string{"uid:5"}) {
			t.Errorf("item = %+v, want no notes and the stored refs", up)
		}
	})
	t.Run("with known fields both rules apply", func(t *testing.T) {
		fields, err := ParseKnownFields("manga=1-9,106,109")
		if err != nil {
			t.Fatal(err)
		}
		up := uploaded()
		Known{Fields: fields, Trackers: trackers(t, "1-5")}.Preserve(up, stored())
		want := slices.Concat(varintField(1, 1), track(1, "new"), track(9, "phone only"), bytesField(110, "notes"))
		if !bytes.Equal(up.Payload, want) || !slices.Equal(up.Refs, []string{"uid:5"}) {
			t.Errorf("item = %x refs %v, want %x and the stored refs", up.Payload, up.Refs, want)
		}
	})
	t.Run("no stored manga leaves the upload alone", func(t *testing.T) {
		up := uploaded()
		known.Preserve(up, nil)
		if !bytes.Equal(up.Payload, uploaded().Payload) {
			t.Errorf("payload = %x, want it unchanged", up.Payload)
		}
	})
	t.Run("a tombstone gives nothing", func(t *testing.T) {
		up, tomb := uploaded(), stored()
		tomb.Deleted = true
		known.Preserve(up, tomb)
		if !bytes.Equal(up.Payload, uploaded().Payload) {
			t.Errorf("payload = %x, want it unchanged", up.Payload)
		}
	})
	t.Run("a chapter is left alone", func(t *testing.T) {
		payload := slices.Concat(bytesField(1, "/c"), track(9, "field 18 of a chapter"))
		up := &merge.Item{Kind: merge.KindChapter, Key: "c", Payload: bytesField(1, "/c")}
		known.Preserve(up, &merge.Item{Kind: merge.KindChapter, Key: "c", Payload: payload})
		if !bytes.Equal(up.Payload, bytesField(1, "/c")) {
			t.Errorf("payload = %x, want it unchanged", up.Payload)
		}
	})
	t.Run("no headers and tracking in the upload replace the stored list", func(t *testing.T) {
		up := uploaded()
		Known{}.Preserve(up, stored())
		if !bytes.Equal(up.Payload, uploaded().Payload) {
			t.Errorf("payload = %x, want it unchanged", up.Payload)
		}
	})
	t.Run("no headers and no tracking in the upload keep the stored list whole", func(t *testing.T) {
		up := &merge.Item{Kind: merge.KindManga, Key: "1|/m", Payload: varintField(1, 1)}
		Known{}.Preserve(up, stored())
		if want := slices.Concat(varintField(1, 1), track(1, "old"), track(9, "phone only")); !bytes.Equal(up.Payload, want) {
			t.Errorf("payload = %x, want the stored tracking and no notes: %x", up.Payload, want)
		}
	})
	t.Run("known fields listing tracking and no tracking in the upload clear the list", func(t *testing.T) {
		fields, err := ParseKnownFields("manga=1-9,18,106,109-112")
		if err != nil {
			t.Fatal(err)
		}
		up := &merge.Item{Kind: merge.KindManga, Key: "1|/m", Payload: varintField(1, 1)}
		Known{Fields: fields}.Preserve(up, stored())
		if !bytes.Equal(up.Payload, varintField(1, 1)) {
			t.Errorf("payload = %x, want it without tracking", up.Payload)
		}
	})
	t.Run("the merged manga decodes with one entry per tracker", func(t *testing.T) {
		up := uploaded()
		known.Preserve(up, stored())
		manga := &pb.BackupManga{}
		if err := proto.Unmarshal(up.Payload, manga); err != nil {
			t.Fatal(err)
		}
		var ids []int32
		for _, entry := range manga.Tracking {
			ids = append(ids, entry.SyncId)
		}
		if !slices.Equal(ids, []int32{1, 9}) || manga.Tracking[0].Title != "new" || manga.Tracking[1].Title != "phone only" {
			t.Errorf("tracking = %v, want tracker 1 from the upload and tracker 9 from the stored copy", manga.Tracking)
		}
	})
}

func rawFieldOf(payload []byte, want protowire.Number) []byte {
	var raw []byte
	for rest := payload; len(rest) > 0; {
		num, _, n := protowire.ConsumeField(rest)
		if n < 0 {
			return nil
		}
		if num == want {
			raw = append(raw, rest[:n]...)
		}
		rest = rest[n:]
	}
	return raw
}
