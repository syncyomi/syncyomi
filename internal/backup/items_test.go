package backup

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func syncItem(kind, key string, version, modifiedAt int64, payload string) *pb.BackupSyncItem {
	return &pb.BackupSyncItem{Kind: kind, Key: key, Version: version, ModifiedAt: modifiedAt, Payload: []byte(payload)}
}

func TestSplitMapsClientItemsOneToOne(t *testing.T) {
	b := &pb.Backup{Items: []*pb.BackupSyncItem{
		syncItem("source_category", "uid:7", 3, 1700000000, "p7"),
		syncItem("source_category", "uid:8", 1, 1700000001, ""),
		syncItem("note", "k", 0, 0, "n"),
	}}

	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	got := items[0]
	if got.Kind != "source_category" || got.Key != "uid:7" || got.Version != 3 || got.ModifiedAt != 1700000000 || string(got.Payload) != "p7" || got.Deleted {
		t.Errorf("first item = %+v", got)
	}
	if items[1].Payload == nil || len(items[1].Payload) != 0 {
		t.Errorf("empty payload must stay a non-nil empty slice for NOT NULL columns, got %#v", items[1].Payload)
	}
}

func TestSplitRejectsAnInvalidClientItemWithoutEchoingItsKeyOrPayload(t *testing.T) {
	cases := []struct {
		name    string
		item    *pb.BackupSyncItem
		want    string
		notWant []string
	}{
		{"built-in kind", syncItem("manga", "1|/m", 1, 1, "builtin"), `kind "manga" is built-in`, []string{"1|/m"}},
		{"uppercase kind", syncItem("Note", "k", 1, 1, "p"), `invalid kind "Note"`, nil},
		{"digit first", syncItem("1abc", "k", 1, 1, "p"), `invalid kind "1abc"`, nil},
		{"empty kind", syncItem("", "k", 1, 1, "p"), "invalid kind", []string{`""`}},
		{"kind with a space", syncItem("my kind", "k", 1, 1, "p"), "invalid kind", []string{"my kind"}},
		{"kind with control bytes", syncItem("a\x1b[31m\nb", "k", 1, 1, "p"), "invalid kind", []string{"\x1b", "\n"}},
		{"kind over 64 bytes", syncItem("a"+strings.Repeat("b", 64), "k", 1, 1, "p"), "invalid kind", []string{"bbbb"}},
		{"empty key", syncItem("note", "", 1, 1, "p"), `kind "note": the key is empty`, nil},
		{"key over 1024 bytes", syncItem("note", strings.Repeat("k", 1025), 1, 1, "p"), "longer than 1024 bytes", []string{"kkkk"}},
		{"key with a NUL byte", syncItem("note", "sec\x00ret", 1, 1, "p"), "the key contains a NUL byte", []string{"sec"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := &pb.Backup{Items: []*pb.BackupSyncItem{syncItem("note", "ok", 1, 1, "a"), tc.item}}

			_, err := Split(b)

			var invalid *InvalidItemError
			if !errors.As(err, &invalid) {
				t.Fatalf("Split error = %v, want an InvalidItemError", err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not say %q", err, tc.want)
			}
			for _, leaked := range append(tc.notWant, "payload") {
				if strings.Contains(err.Error(), leaked) {
					t.Errorf("error %q echoes %q", err, leaked)
				}
			}
		})
	}
}

func TestSplitAcceptsClientKeysUpToTheLimit(t *testing.T) {
	b := &pb.Backup{Items: []*pb.BackupSyncItem{syncItem("note", strings.Repeat("k", 1024), 1, 1, "p")}}

	items, err := Split(b)
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %v, err = %v", items, err)
	}
}

func TestSplitKeepsTheHigherCopyOfADuplicateClientItem(t *testing.T) {
	b := &pb.Backup{Items: []*pb.BackupSyncItem{
		syncItem("note", "k", 1, 5, "old"),
		syncItem("note", "k", 2, 1, "new"),
		syncItem("note", "k", 1, 9, "older"),
	}}

	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || string(items[0].Payload) != "new" {
		t.Errorf("items = %+v", items)
	}
}

func TestClientItemsAreNotCapturedAsUnknownFields(t *testing.T) {
	unknown := protowire.AppendTag(nil, 9000, protowire.BytesType)
	unknown = protowire.AppendBytes(unknown, []byte("a"))
	raw := protowire.AppendTag(nil, 11001, protowire.BytesType)
	raw = protowire.AppendBytes(raw, mustEncode(t, syncItem("note", "k", 1, 1, "p")))
	raw = append(raw, unknown...)

	decoded, err := Decode(raw, NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	items, err := Split(decoded)
	if err != nil {
		t.Fatal(err)
	}

	byKind := map[merge.Kind]*merge.Item{}
	for _, it := range items {
		byKind[it.Kind] = it
	}
	if len(items) != 2 || byKind["note"] == nil || byKind[merge.KindExtra] == nil {
		t.Fatalf("items = %+v", items)
	}
	if string(byKind[merge.KindExtra].Payload) != string(unknown) {
		t.Errorf("extra = %x, want only the unknown field %x", byKind[merge.KindExtra].Payload, unknown)
	}
}

func TestRenderEmitsLiveClientItemsSortedAndSkipsDeleted(t *testing.T) {
	items := []*merge.Item{
		{Kind: "note", Key: "b", Version: 2, ModifiedAt: 20, Payload: []byte("pb")},
		{Kind: "alpha", Key: "z", Payload: []byte("pz")},
		{Kind: "note", Key: "a", Version: 1, ModifiedAt: 10, Payload: []byte("pa")},
		{Kind: "note", Key: "gone", Deleted: true, Payload: []byte("x")},
	}

	b, err := Render(items)
	if err != nil {
		t.Fatal(err)
	}
	want := []*pb.BackupSyncItem{
		syncItem("alpha", "z", 0, 0, "pz"),
		syncItem("note", "a", 1, 10, "pa"),
		syncItem("note", "b", 2, 20, "pb"),
	}
	if len(b.Items) != len(want) {
		t.Fatalf("rendered %v", b.Items)
	}
	for i := range want {
		if !proto.Equal(want[i], b.Items[i]) {
			t.Errorf("items[%d] = %v, want %v", i, b.Items[i], want[i])
		}
	}
	if len(b.ProtoReflect().GetUnknown()) != 0 {
		t.Errorf("client items leaked into unknown fields: %x", b.ProtoReflect().GetUnknown())
	}
}

func TestDeletedItemsListsClientKindTombstonesByName(t *testing.T) {
	out := DeletedItems([]*merge.Item{
		{Kind: "note", Key: "k", Deleted: true, Seq: 4, ModifiedAt: 99},
		{Kind: "note", Key: "live"},
		{Kind: merge.KindManga, Key: "1|/m", Deleted: true, Seq: 5},
	})
	want := []*pb.BackupDeletedItem{
		{Kind: "manga", Key: "1|/m", Seq: 5},
		{Kind: "note", Key: "k", Seq: 4, At: 99},
	}
	if len(out) != len(want) {
		t.Fatalf("deleted = %v", out)
	}
	for i := range want {
		if !proto.Equal(want[i], out[i]) {
			t.Errorf("deleted[%d] = %v, want %v", i, out[i], want[i])
		}
	}
}

func TestClientItemsSurviveSplitAndRender(t *testing.T) {
	in := &pb.Backup{Items: []*pb.BackupSyncItem{
		syncItem("source_category", "uid:1", 2, 100, "one"),
		syncItem("source_category", "uid:2", 1, 200, "two"),
	}}
	items, err := Split(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Render(items)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(in, out) {
		t.Errorf("round trip = %v, want %v", out, in)
	}
}

func unknownField(num protowire.Number, typ protowire.Type, body []byte) []byte {
	out := protowire.AppendTag(nil, num, typ)
	switch typ {
	case protowire.VarintType:
		return protowire.AppendVarint(out, 7)
	case protowire.BytesType:
		return protowire.AppendBytes(out, body)
	}
	panic("unsupported type")
}

func TestSplitKeepsReservedEnvelopeFieldsOutOfExtra(t *testing.T) {
	forks := unknownField(9000, protowire.BytesType, []byte("fork"))
	raw := slices.Concat(
		unknownField(11001, protowire.VarintType, nil),
		forks,
		unknownField(11000, protowire.VarintType, nil),
	)
	decoded, err := Decode(raw, NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Items) != 0 || len(decoded.Deletions) != 0 {
		t.Fatalf("a wrong wire type must not decode as the field: items=%v deletions=%v", decoded.Items, decoded.Deletions)
	}

	items, err := Split(decoded)
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 1 || items[0].Kind != merge.KindExtra || !bytes.Equal(items[0].Payload, forks) {
		t.Errorf("items = %+v, want one extra holding only %x", items, forks)
	}
}

func TestSplitStoresNoExtraWhenOnlyReservedFieldsRemain(t *testing.T) {
	decoded, err := Decode(unknownField(11001, protowire.VarintType, nil), NoLimit)
	if err != nil {
		t.Fatal(err)
	}

	items, err := Split(decoded)
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 0 {
		t.Errorf("items = %+v, want none", items)
	}
}

func TestRenderDropsReservedEnvelopeFieldsFromAStoredExtra(t *testing.T) {
	forks := unknownField(9000, protowire.BytesType, []byte("fork"))
	stale := slices.Concat(
		unknownField(11001, protowire.BytesType, mustEncode(t, syncItem("note", "k", 1, 1, "stale"))),
		forks,
		unknownField(11000, protowire.BytesType, mustEncode(t, &pb.BackupDeletedItem{Kind: "note", Key: "k"})),
	)

	b, err := Render([]*merge.Item{
		{Kind: merge.KindExtra, Key: merge.ExtraItemKey, Payload: stale},
		{Kind: "note", Key: "k", Version: 2, ModifiedAt: 2, Payload: []byte("live")},
	})
	if err != nil {
		t.Fatal(err)
	}
	wire, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(wire, NoLimit)
	if err != nil {
		t.Fatal(err)
	}

	if len(decoded.Items) != 1 || string(decoded.Items[0].Payload) != "live" || len(decoded.Deletions) != 0 {
		t.Errorf("items = %v deletions = %v, want only the live item", decoded.Items, decoded.Deletions)
	}
	if got := decoded.ProtoReflect().GetUnknown(); !bytes.Equal(got, forks) {
		t.Errorf("unknown = %x, want only %x", got, forks)
	}
}

func TestRenderLeavesAnExtraWithoutReservedFieldsUntouched(t *testing.T) {
	forks := unknownField(9000, protowire.BytesType, []byte("fork"))

	b, err := Render([]*merge.Item{{Kind: merge.KindExtra, Key: merge.ExtraItemKey, Payload: forks}})
	if err != nil {
		t.Fatal(err)
	}

	if got := b.ProtoReflect().GetUnknown(); !bytes.Equal(got, forks) {
		t.Errorf("unknown = %x, want %x", got, forks)
	}
}

func TestSplitDroppingInvalidKeepsTheValidItemsAndCountsTheOthers(t *testing.T) {
	b := &pb.Backup{Items: []*pb.BackupSyncItem{
		syncItem("note", "ok", 1, 1, "a"),
		syncItem("manga", "1|/m", 1, 1, "builtin"),
		syncItem("Note", "k", 1, 1, "uppercase"),
		syncItem("note", "", 1, 1, "empty key"),
		syncItem("note", strings.Repeat("k", 1025), 1, 1, "long key"),
		syncItem("note", "ok2", 1, 1, "b"),
	}}

	items, dropped, err := SplitDroppingInvalid(b)

	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, it := range items {
		keys = append(keys, it.Key)
	}
	if !slices.Equal(keys, []string{"ok", "ok2"}) || dropped != 4 {
		t.Errorf("kept %q and dropped %d, want [ok ok2] and 4", keys, dropped)
	}
}

func TestRenderFailsClosedOnAStoredExtraItCannotParse(t *testing.T) {
	forks := unknownField(9000, protowire.BytesType, []byte("fork"))
	reserved := unknownField(11001, protowire.BytesType, mustEncode(t, syncItem("note", "k", 1, 1, "stale")))
	truncated := protowire.AppendTag(nil, 11001, protowire.BytesType)
	truncated = append(truncated, 9, 'x', 'y')

	b, err := Render([]*merge.Item{{Kind: merge.KindExtra, Key: merge.ExtraItemKey, Payload: slices.Concat(forks, reserved, truncated)}})
	if err != nil {
		t.Fatal(err)
	}

	if got := b.ProtoReflect().GetUnknown(); !bytes.Equal(got, forks) {
		t.Errorf("unknown = %x, want only the fields before the unparsable tail: %x", got, forks)
	}
}
