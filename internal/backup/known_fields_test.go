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
	"google.golang.org/protobuf/reflect/protoreflect"
)

const limitedClientHeader = "manga=1-9,13,14,16-18,100,101,103-106,109,111,112;chapter=1-13;history=1,2"

func TestParseKnownFields_AcceptsRangesAndSingleNumbersPerKind(t *testing.T) {
	known, err := ParseKnownFields(limitedClientHeader)
	if err != nil {
		t.Fatalf("ParseKnownFields: %v", err)
	}
	wantManga := map[protowire.Number]bool{
		1: true, 5: true, 9: true, 10: false, 12: false, 13: true, 14: true, 15: false, 16: true, 18: true, 19: false,
		100: true, 101: true, 102: false, 103: true, 106: true, 107: false, 108: false, 109: true, 110: false,
		111: true, 112: true, 113: false, 600: false, 800: false,
	}
	for num, want := range wantManga {
		if got := known[merge.KindManga].Has(num); got != want {
			t.Errorf("manga field %d declared = %v, want %v", num, got, want)
		}
	}
	if !known[merge.KindChapter].Has(13) || known[merge.KindChapter].Has(14) {
		t.Errorf("chapter set = %+v, want 1-13", known[merge.KindChapter])
	}
	if !known[merge.KindHistory].Has(2) || known[merge.KindHistory].Has(3) {
		t.Errorf("history set = %+v, want 1,2", known[merge.KindHistory])
	}
	if len(known) != 3 {
		t.Errorf("kinds = %d, want 3", len(known))
	}
}

func TestParseKnownFields_Accepts(t *testing.T) {
	tests := []struct {
		name    string
		header  string
		kind    merge.Kind
		has     []protowire.Number
		hasNot  []protowire.Number
		noKinds []merge.Kind
	}{
		{name: "one kind leaves the others undeclared", header: "history=1,2", kind: merge.KindHistory, has: []protowire.Number{1, 2}, hasNot: []protowire.Number{3}, noKinds: []merge.Kind{merge.KindManga, merge.KindChapter}},
		{name: "whitespace around every separator", header: " history = 1 , 2 ;\tchapter = 1 - 13 ", kind: merge.KindChapter, has: []protowire.Number{1, 13}, hasNot: []protowire.Number{14}},
		{name: "a number listed twice", header: "history=1,2,2,1", kind: merge.KindHistory, has: []protowire.Number{1, 2}, hasNot: []protowire.Number{3}},
		{name: "overlapping and unordered ranges", header: "chapter=10-13,1-11,12", kind: merge.KindChapter, has: []protowire.Number{1, 9, 13}, hasNot: []protowire.Number{14}},
		{name: "a range of one number", header: "history=1-1,2-2", kind: merge.KindHistory, has: []protowire.Number{1, 2}, hasNot: []protowire.Number{3}},
		{name: "the largest protobuf field number", header: "history=1-536870911", kind: merge.KindHistory, has: []protowire.Number{3, 536870911}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			known, err := ParseKnownFields(tc.header)
			if err != nil {
				t.Fatalf("ParseKnownFields(%q): %v", tc.header, err)
			}
			for _, num := range tc.has {
				if !known[tc.kind].Has(num) {
					t.Errorf("field %d not declared, want declared", num)
				}
			}
			for _, num := range tc.hasNot {
				if known[tc.kind].Has(num) {
					t.Errorf("field %d declared, want not declared", num)
				}
			}
			for _, kind := range tc.noKinds {
				if _, ok := known[kind]; ok {
					t.Errorf("kind %s declared, want absent", kind)
				}
			}
		})
	}
}

func TestParseKnownFields_Rejects(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{name: "an empty header", header: "", want: "empty"},
		{name: "only whitespace", header: " \t ", want: "empty"},
		{name: "a trailing separator", header: "history=1,2;", want: "empty"},
		{name: "a kind without a list", header: "history", want: "history"},
		{name: "a kind with an empty list", header: "history=", want: "history"},
		{name: "an empty list entry", header: "history=1,,2", want: "history"},
		{name: "an unknown kind", header: "category=1-3", want: `"category"`},
		{name: "a client-defined kind", header: "source_category=1", want: `"source_category"`},
		{name: "an upper-case kind", header: "History=1,2", want: "History"},
		{name: "a kind listed twice", header: "history=1,2;history=1-3", want: "twice"},
		{name: "a word for a number", header: "history=1,two", want: `"two"`},
		{name: "a negative number", header: "history=1,2,-3", want: `"-3"`},
		{name: "a signed number", header: "history=+1,2", want: `"+1"`},
		{name: "a fraction", header: "history=1,2.5", want: `"2.5"`},
		{name: "hexadecimal", header: "history=1,2,0x3", want: `"0x3"`},
		{name: "field number zero", header: "history=0-2", want: `"0-2"`},
		{name: "a number past the protobuf limit", header: "history=1,2,536870912", want: `"536870912"`},
		{name: "a number that overflows", header: "history=1,2,99999999999999999999999999", want: "99999999999999999999999999"},
		{name: "a descending range", header: "chapter=13-1", want: `"13-1"`},
		{name: "an open range", header: "chapter=1-", want: `"1-"`},
		{name: "a range with three ends", header: "chapter=1-5-13", want: `"1-5-13"`},
		{name: "a second equals sign", header: "history=1=2", want: `"1=2"`},
		{name: "a control character", header: "history=1,2\x00", want: "history"},
		{name: "manga without its source field", header: "manga=2-200", want: "manga must list field 1"},
		{name: "manga without its version field", header: "manga=1-108,110", want: "manga must list field 109"},
		{name: "manga without its modified time", header: "manga=1-105,107-200", want: "manga must list field 106"},
		{name: "chapter without its version field", header: "chapter=1-11,13", want: "chapter must list field 12"},
		{name: "chapter without its modified time", header: "chapter=1-10,12", want: "chapter must list field 11"},
		{name: "history without its last read time", header: "history=1", want: "history must list field 2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			known, err := ParseKnownFields(tc.header)
			if err == nil {
				t.Fatalf("ParseKnownFields(%q) = %+v, want an error", tc.header, known)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to name %s", err, tc.want)
			}
			if known != nil {
				t.Errorf("known = %+v alongside an error, want nil", known)
			}
		})
	}
}

func TestRequiredFields_AreTheOnesTheItemIsDerivedFrom(t *testing.T) {
	tests := []struct {
		kind merge.Kind
		msg  proto.Message
		want []protoreflect.Name
	}{
		{merge.KindManga, &pb.BackupManga{}, []protoreflect.Name{"source", "url", "last_modified_at", "version"}},
		{merge.KindChapter, &pb.BackupChapter{}, []protoreflect.Name{"url", "last_modified_at", "version"}},
		{merge.KindHistory, &pb.BackupHistory{}, []protoreflect.Name{"url", "last_read"}},
	}
	for _, tc := range tests {
		fields := tc.msg.ProtoReflect().Descriptor().Fields()
		var got []protoreflect.Name
		for _, num := range requiredFields[tc.kind] {
			got = append(got, fields.ByNumber(num).Name())
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s required fields = %v, want %v", tc.kind, got, tc.want)
		}
		if oneofs := tc.msg.ProtoReflect().Descriptor().Oneofs(); hasRealOneof(oneofs) {
			t.Errorf("%s has a oneof: appending a preserved member after an uploaded one would override it", tc.kind)
		}
	}
}

func hasRealOneof(oneofs protoreflect.OneofDescriptors) bool {
	for i := range oneofs.Len() {
		if !oneofs.Get(i).IsSynthetic() {
			return true
		}
	}
	return false
}

func preserveFields(upload, stored []byte, known FieldSet) []byte {
	return completePayload(upload, stored, &known, nil)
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

func fieldSet(t *testing.T, list string) FieldSet {
	t.Helper()
	set, err := parseFieldSet(list)
	if err != nil {
		t.Fatalf("parseFieldSet(%q): %v", list, err)
	}
	return set
}

func varintField(num protowire.Number, v uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(nil, num, protowire.VarintType), v)
}

func bytesField(num protowire.Number, v string) []byte {
	return protowire.AppendString(protowire.AppendTag(nil, num, protowire.BytesType), v)
}

func fixed32Field(num protowire.Number, v uint32) []byte {
	return protowire.AppendFixed32(protowire.AppendTag(nil, num, protowire.Fixed32Type), v)
}

func fixed64Field(num protowire.Number, v uint64) []byte {
	return protowire.AppendFixed64(protowire.AppendTag(nil, num, protowire.Fixed64Type), v)
}

func groupField(num protowire.Number, inner []byte) []byte {
	b := protowire.AppendTag(nil, num, protowire.StartGroupType)
	b = append(b, inner...)
	return protowire.AppendTag(b, num, protowire.EndGroupType)
}

func TestPreserveFields(t *testing.T) {
	upload := slices.Concat(varintField(1, 7), bytesField(2, "/m"))
	nested := groupField(54, slices.Concat(varintField(1, 1), groupField(2, bytesField(3, "deep"))))

	tests := []struct {
		name   string
		upload []byte
		stored []byte
		known  string
		want   []byte
	}{
		{
			name:   "a varint field the client does not model is kept",
			upload: upload, stored: slices.Concat(varintField(1, 7), varintField(50, 300)), known: "1,2",
			want: slices.Concat(upload, varintField(50, 300)),
		},
		{
			name:   "a fixed64 field is kept",
			upload: upload, stored: fixed64Field(51, 1<<60), known: "1,2",
			want: slices.Concat(upload, fixed64Field(51, 1<<60)),
		},
		{
			name:   "a length-delimited field is kept",
			upload: upload, stored: bytesField(52, "notes"), known: "1,2",
			want: slices.Concat(upload, bytesField(52, "notes")),
		},
		{
			name:   "a fixed32 field is kept",
			upload: upload, stored: fixed32Field(53, 0xdeadbeef), known: "1,2",
			want: slices.Concat(upload, fixed32Field(53, 0xdeadbeef)),
		},
		{
			name:   "a group is kept with everything nested in it",
			upload: upload, stored: nested, known: "1,2",
			want: slices.Concat(upload, nested),
		},
		{
			name:   "an empty length-delimited field is kept",
			upload: upload, stored: bytesField(52, ""), known: "1,2",
			want: slices.Concat(upload, bytesField(52, "")),
		},
		{
			name:   "every entry of a repeated field is kept in its stored order",
			upload: upload, stored: slices.Concat(bytesField(60, "b"), varintField(1, 9), bytesField(60, "a"), bytesField(60, "b")), known: "1,2",
			want: slices.Concat(upload, bytesField(60, "b"), bytesField(60, "a"), bytesField(60, "b")),
		},
		{
			name:   "preserved fields keep their stored order across numbers",
			upload: upload, stored: slices.Concat(varintField(800, 1), varintField(113, 2), bytesField(600, "x")), known: "1,2",
			want: slices.Concat(upload, varintField(800, 1), varintField(113, 2), bytesField(600, "x")),
		},
		{
			name:   "a declared field the upload leaves out is cleared",
			upload: varintField(1, 7), stored: slices.Concat(varintField(1, 7), bytesField(2, "/old")), known: "1,2",
			want: varintField(1, 7),
		},
		{
			name:   "a declared field is taken from the upload",
			upload: upload, stored: slices.Concat(varintField(1, 99), bytesField(2, "/old")), known: "1,2",
			want: upload,
		},
		{
			name:   "an undeclared field present on both sides is taken from the upload",
			upload: slices.Concat(upload, bytesField(60, "new")), stored: slices.Concat(bytesField(60, "old"), bytesField(60, "older"), varintField(61, 4)), known: "1,2",
			want: slices.Concat(upload, bytesField(60, "new"), varintField(61, 4)),
		},
		{
			name:   "an undeclared field only the upload carries stays",
			upload: slices.Concat(upload, fixed32Field(9000, 1)), stored: varintField(61, 4), known: "1,2",
			want: slices.Concat(upload, fixed32Field(9000, 1), varintField(61, 4)),
		},
		{
			name:   "nothing to keep leaves the upload untouched",
			upload: upload, stored: upload, known: "1,2",
			want: upload,
		},
		{
			name:   "an empty stored payload leaves the upload untouched",
			upload: upload, stored: nil, known: "1,2",
			want: upload,
		},
		{
			name:   "an empty upload still receives the stored fields",
			upload: nil, stored: varintField(61, 4), known: "1,2",
			want: varintField(61, 4),
		},
		{
			name:   "a stored payload cut off mid-field keeps nothing",
			upload: upload, stored: slices.Concat(varintField(61, 4), bytesField(52, "notes")[:4]), known: "1,2",
			want: upload,
		},
		{
			name:   "a stored length running past the end keeps nothing",
			upload: upload, stored: append(protowire.AppendTag(varintField(61, 4), 52, protowire.BytesType), 0xff, 0xff, 0xff, 0xff, 0x0f), known: "1,2",
			want: upload,
		},
		{
			name:   "a stored group that never closes keeps nothing",
			upload: upload, stored: protowire.AppendTag(varintField(61, 4), 54, protowire.StartGroupType), known: "1,2",
			want: upload,
		},
		{
			name:   "a stray group end in the stored payload keeps nothing",
			upload: upload, stored: protowire.AppendTag(varintField(61, 4), 54, protowire.EndGroupType), known: "1,2",
			want: upload,
		},
		{
			name:   "a reserved wire type in the stored payload keeps nothing",
			upload: upload, stored: append(varintField(61, 4), 6<<3|6, 0x01), known: "1,2",
			want: upload,
		},
		{
			name:   "field number zero in the stored payload keeps nothing",
			upload: upload, stored: append(varintField(61, 4), 0x00, 0x01), known: "1,2",
			want: upload,
		},
		{
			name:   "an unterminated varint in the stored payload keeps nothing",
			upload: upload, stored: []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, known: "1,2",
			want: upload,
		},
		{
			name:   "an upload that cannot be read is passed through",
			upload: []byte{0x0a, 0x05, 'x'}, stored: varintField(61, 4), known: "1,2",
			want: []byte{0x0a, 0x05, 'x'},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uploadBefore, storedBefore := slices.Clone(tc.upload), slices.Clone(tc.stored)

			got := preserveFields(tc.upload, tc.stored, fieldSet(t, tc.known))

			if !bytes.Equal(got, tc.want) {
				t.Errorf("merged = %x, want %x", got, tc.want)
			}
			if !bytes.Equal(tc.upload, uploadBefore) || !bytes.Equal(tc.stored, storedBefore) {
				t.Error("an input slice was modified")
			}
			if again := preserveFields(tc.upload, tc.stored, fieldSet(t, tc.known)); !bytes.Equal(again, got) {
				t.Errorf("second run = %x, want the same bytes %x", again, got)
			}
		})
	}
}

func TestPreserveFields_NeverWritesIntoTheUploadsSpareCapacity(t *testing.T) {
	backing := append(make([]byte, 0, 64), varintField(1, 7)...)
	sentinel := backing[:cap(backing)]

	got := preserveFields(backing, varintField(61, 4), fieldSet(t, "1"))

	if want := slices.Concat(varintField(1, 7), varintField(61, 4)); !bytes.Equal(got, want) {
		t.Fatalf("merged = %x, want %x", got, want)
	}
	if !bytes.Equal(sentinel[len(backing):], make([]byte, cap(backing)-len(backing))) {
		t.Error("the upload's backing array was written past its length")
	}
}

func FuzzPreserveFields(f *testing.F) {
	f.Add(slices.Concat(varintField(1, 7), bytesField(2, "/m")), slices.Concat(varintField(61, 4), bytesField(52, "notes")))
	f.Add([]byte{0x0a, 0x05, 'x'}, []byte{0xff, 0xff})
	f.Add([]byte(nil), groupField(54, varintField(1, 1)))
	known, err := parseFieldSet("1,2")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, upload, stored []byte) {
		got := preserveFields(upload, stored, known)
		if !bytes.HasPrefix(got, upload) {
			t.Fatalf("merged %x does not start with the upload %x", got, upload)
		}
		if len(got) > len(upload)+len(stored) {
			t.Fatalf("merged is %d bytes, more than both inputs together", len(got))
		}
	})
}

func TestKnownFieldsPreserve(t *testing.T) {
	known, err := ParseKnownFields("manga=1-9,16,18,100-106,109;history=1,2")
	if err != nil {
		t.Fatal(err)
	}
	stored := func() *merge.Item {
		return &merge.Item{Kind: merge.KindManga, Key: "1|/m", Refs: []string{"uid:5"}, Payload: slices.Concat(varintField(1, 1), bytesField(110, "notes"))}
	}
	uploaded := func() *merge.Item {
		return &merge.Item{Kind: merge.KindManga, Key: "1|/m", Payload: varintField(1, 1)}
	}
	merged := slices.Concat(varintField(1, 1), bytesField(110, "notes"))

	t.Run("a stored live item gives its unmodelled fields", func(t *testing.T) {
		up := uploaded()
		Known{Fields: known}.Preserve(up, stored())
		if !bytes.Equal(up.Payload, merged) {
			t.Errorf("payload = %x, want %x", up.Payload, merged)
		}
	})
	t.Run("no stored item leaves the upload alone", func(t *testing.T) {
		up := uploaded()
		Known{Fields: known}.Preserve(up, nil)
		if !bytes.Equal(up.Payload, varintField(1, 1)) || up.Refs != nil {
			t.Errorf("item = %+v, want it unchanged", up)
		}
	})
	t.Run("a tombstone gives nothing", func(t *testing.T) {
		up, tomb := uploaded(), stored()
		tomb.Deleted = true
		Known{Fields: known}.Preserve(up, tomb)
		if !bytes.Equal(up.Payload, varintField(1, 1)) || up.Refs != nil {
			t.Errorf("item = %+v, want it unchanged", up)
		}
	})
	t.Run("a kind the header does not list is left alone", func(t *testing.T) {
		up := &merge.Item{Kind: merge.KindChapter, Key: "c", Payload: bytesField(1, "/c")}
		Known{Fields: known}.Preserve(up, &merge.Item{Kind: merge.KindChapter, Key: "c", Payload: slices.Concat(bytesField(1, "/c"), bytesField(50, "x"))})
		if !bytes.Equal(up.Payload, bytesField(1, "/c")) {
			t.Errorf("payload = %x, want it unchanged", up.Payload)
		}
	})
	t.Run("no header keeps the categories the upload does not state and nothing else", func(t *testing.T) {
		up := uploaded()
		Known{}.Preserve(up, stored())
		if !bytes.Equal(up.Payload, varintField(1, 1)) || !slices.Equal(up.Refs, []string{"uid:5"}) {
			t.Errorf("item = %+v, want the uploaded payload and the stored refs", up)
		}
	})
	t.Run("no header and categories in the upload replace the stored ones", func(t *testing.T) {
		up := uploaded()
		up.Refs = []string{"uid:9"}
		Known{}.Preserve(up, stored())
		if !slices.Equal(up.Refs, []string{"uid:9"}) {
			t.Errorf("refs = %v, want the uploaded [uid:9]", up.Refs)
		}
	})
	t.Run("no header leaves a chapter alone", func(t *testing.T) {
		up := &merge.Item{Kind: merge.KindChapter, Key: "c", Payload: bytesField(1, "/c")}
		Known{}.Preserve(up, &merge.Item{Kind: merge.KindChapter, Key: "c", Refs: []string{"x"}, Payload: slices.Concat(bytesField(1, "/c"), bytesField(18, "x"))})
		if !bytes.Equal(up.Payload, bytesField(1, "/c")) || up.Refs != nil {
			t.Errorf("item = %+v, want it unchanged", up)
		}
	})
	t.Run("a client that does not model categories keeps the stored ones", func(t *testing.T) {
		up := uploaded()
		Known{Fields: known}.Preserve(up, stored())
		if !slices.Equal(up.Refs, []string{"uid:5"}) {
			t.Errorf("refs = %v, want the stored [uid:5]", up.Refs)
		}
	})
	t.Run("categories the upload carries win even when not declared", func(t *testing.T) {
		up := uploaded()
		up.Refs = []string{"uid:9"}
		Known{Fields: known}.Preserve(up, stored())
		if !slices.Equal(up.Refs, []string{"uid:9"}) {
			t.Errorf("refs = %v, want the uploaded [uid:9]", up.Refs)
		}
	})
	t.Run("a client that models categories can clear them", func(t *testing.T) {
		withCategories, err := ParseKnownFields("manga=1-9,16-18,100-106,109")
		if err != nil {
			t.Fatal(err)
		}
		up := uploaded()
		Known{Fields: withCategories}.Preserve(up, stored())
		if len(up.Refs) != 0 {
			t.Errorf("refs = %v, want none", up.Refs)
		}
	})
	t.Run("kept category refs are a copy of the stored ones", func(t *testing.T) {
		up, cur := uploaded(), stored()
		Known{Fields: known}.Preserve(up, cur)
		up.Refs[0] = "uid:1"
		if cur.Refs[0] != "uid:5" {
			t.Error("changing the upload's refs changed the stored item")
		}
	})
}

func TestPreserveFields_AllocatesNothingWhenNothingIsKept(t *testing.T) {
	known := fieldSet(t, "1-13")
	chapter := slices.Concat(bytesField(1, "/c1"), bytesField(2, "Chapter 1"), varintField(4, 1), varintField(11, 2000), varintField(12, 2))
	stored := slices.Concat(chapter, bytesField(13, "memo"))

	allocs := testing.AllocsPerRun(100, func() { preserveFields(chapter, stored, known) })

	if allocs != 0 {
		t.Errorf("allocations = %v, want 0 when the stored copy has no field to keep", allocs)
	}
}

func BenchmarkPreserveFields_NothingKept(b *testing.B) {
	known, err := parseFieldSet("1-13")
	if err != nil {
		b.Fatal(err)
	}
	chapter := slices.Concat(bytesField(1, "/c1"), bytesField(2, "Chapter 1"), varintField(4, 1), varintField(11, 2000), varintField(12, 2))
	b.ReportAllocs()
	for b.Loop() {
		preserveFields(chapter, chapter, known)
	}
}

func TestPreserveFields_APayloadPastTheSizeCapKeepsNothing(t *testing.T) {
	known := fieldSet(t, "1,2")
	upload := slices.Concat(varintField(1, 7), bytesField(9000, "carried"))
	tagAndLength := len(bytesField(60, strings.Repeat("x", maxPreservedPayloadBytes))) - maxPreservedPayloadBytes
	fits := bytesField(60, strings.Repeat("x", maxPreservedPayloadBytes-len(upload)-tagAndLength))
	tooBig := bytesField(60, strings.Repeat("x", maxPreservedPayloadBytes-len(upload)-tagAndLength+1))

	if got := preserveFields(upload, fits, known); len(got) != maxPreservedPayloadBytes {
		t.Errorf("merged = %d bytes, want the stored field kept at exactly the cap of %d", len(got), maxPreservedPayloadBytes)
	}
	if got := preserveFields(upload, tooBig, known); !bytes.Equal(got, upload) {
		t.Errorf("merged = %d bytes, want the upload unchanged (%d bytes) one byte past the cap", len(got), len(upload))
	}
}

func TestKnownFieldKinds_AreTheKindsTheParserAccepts(t *testing.T) {
	kinds := KnownFieldKinds()
	if !slices.Equal(kinds, []string{"manga", "chapter", "history"}) {
		t.Fatalf("kinds = %v, want [manga chapter history]", kinds)
	}
	if len(kinds) != len(requiredFields) {
		t.Errorf("%d kinds advertised, %d accepted", len(kinds), len(requiredFields))
	}
	for _, kind := range kinds {
		if _, ok := requiredFields[merge.Kind(kind)]; !ok {
			t.Errorf("kind %s is advertised but the parser rejects it", kind)
		}
	}
	kinds[0] = "changed"
	if KnownFieldKinds()[0] != "manga" {
		t.Error("the returned slice shares its backing array with the next caller")
	}
}

func TestParseFieldSet_DoesNotShareItsRangesBetweenSets(t *testing.T) {
	set := fieldSet(t, "5-6,1-2,2-3,9")
	if want := []fieldRange{{1, 3}, {5, 6}, {9, 9}}; !slices.Equal(set.ranges, want) {
		t.Errorf("ranges = %v, want %v", set.ranges, want)
	}
}
