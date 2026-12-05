package merge

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func custom(kind, key string, version, modifiedAt int64, payload string) *Item {
	return &Item{Kind: Kind(kind), Key: key, Version: version, ModifiedAt: modifiedAt, Payload: []byte(payload)}
}

func TestIsCustomKind(t *testing.T) {
	cases := []struct {
		name string
		kind string
		want bool
	}{
		{"plain name", "source_category", true},
		{"single letter", "a", true},
		{"digits dots dashes", "x1.y-2_z", true},
		{"longest allowed", "a" + strings.Repeat("b", 63), true},
		{"too long", "a" + strings.Repeat("b", 64), false},
		{"empty", "", false},
		{"starts with digit", "1abc", false},
		{"starts with underscore", "_abc", false},
		{"uppercase", "Source", false},
		{"space", "my kind", false},
		{"slash", "a/b", false},
		{"colon", "a:b", false},
		{"non ascii", "kategorieä", false},
		{"manga", "manga", false},
		{"chapter", "chapter", false},
		{"history", "history", false},
		{"category", "category", false},
		{"source", "source", false},
		{"app_pref", "app_pref", false},
		{"source_pref", "source_pref", false},
		{"ext_store", "ext_store", false},
		{"saved_search", "saved_search", false},
		{"extra", "extra", false},
		{"builtin as prefix", "manga2", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsCustomKind(Kind(tc.kind)); got != tc.want {
				t.Errorf("IsCustomKind(%q) = %v, want %v", tc.kind, got, tc.want)
			}
		})
	}
}

func TestParseKindAcceptsCustomKinds(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		want   Kind
		wantOK bool
	}{
		{"builtin", "manga", KindManga, true},
		{"custom", "source_category", Kind("source_category"), true},
		{"invalid custom", "Source Category", "", false},
		{"empty", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseKind(tc.in)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ParseKind(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestValidKey(t *testing.T) {
	cases := []struct {
		name string
		kind Kind
		key  string
		want bool
	}{
		{"plain", "note", "uid:7", true},
		{"separator byte", "note", "a\x1fb", true},
		{"client key at the limit", "note", strings.Repeat("k", 1024), true},
		{"client key over the limit", "note", strings.Repeat("k", 1025), false},
		{"built-in key at the limit", KindHistory, strings.Repeat("k", 4096), true},
		{"built-in key over the limit", KindHistory, strings.Repeat("k", 4097), false},
		{"built-in key above the client limit", KindManga, strings.Repeat("k", 1025), true},
		{"empty", "note", "", false},
		{"nul byte", "note", "a\x00b", false},
		{"nul byte in a built-in key", KindManga, "a\x00b", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidKey(tc.kind, tc.key); got != tc.want {
				t.Errorf("ValidKey(%q, %d bytes) = %v, want %v", tc.kind, len(tc.key), got, tc.want)
			}
		})
	}
}

func TestPrintableKindName(t *testing.T) {
	cases := []struct {
		name string
		kind string
		want bool
	}{
		{"plain", "source_category", true},
		{"uppercase", "Source.Category-1", true},
		{"built-in", "manga", true},
		{"longest allowed", strings.Repeat("a", 64), true},
		{"over the kind length limit", strings.Repeat("a", 65), false},
		{"empty", "", false},
		{"space", "my kind", false},
		{"control byte", "a\x1bb", false},
		{"newline", "a\nb", false},
		{"non ascii", "kategorieä", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PrintableKindName(tc.kind); got != tc.want {
				t.Errorf("PrintableKindName(%q) = %v, want %v", tc.kind, got, tc.want)
			}
		})
	}
}

func TestKeyProblemNamesTheProblemWithoutTheKey(t *testing.T) {
	cases := []struct {
		name string
		kind Kind
		key  string
		want string
	}{
		{"valid", "note", "k", ""},
		{"empty", "note", "", "empty"},
		{"nul byte", "note", "secret\x00key", "NUL"},
		{"client key too long", "note", strings.Repeat("k", 1025), "1024"},
		{"built-in key too long", KindManga, strings.Repeat("k", 4097), "4096"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := KeyProblem(tc.kind, tc.key)
			if tc.want == "" {
				if got != "" {
					t.Errorf("KeyProblem = %q, want none", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) || strings.Contains(got, "secret") || strings.Contains(got, "kkkk") {
				t.Errorf("KeyProblem = %q, want it to mention %q and not echo the key", got, tc.want)
			}
		})
	}
}

func TestEveryKindConstantIsBuiltin(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var declared []Kind
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			value := spec.(*ast.ValueSpec)
			if typ, ok := value.Type.(*ast.Ident); !ok || typ.Name != "Kind" {
				continue
			}
			for _, expr := range value.Values {
				name, err := strconv.Unquote(expr.(*ast.BasicLit).Value)
				if err != nil {
					t.Fatal(err)
				}
				declared = append(declared, Kind(name))
			}
		}
	}

	if len(declared) == 0 {
		t.Fatal("found no Kind constants")
	}
	for _, kind := range declared {
		if !slices.Contains(BuiltinKinds, kind) {
			t.Errorf("Kind %q is declared but missing from BuiltinKinds", kind)
		}
	}
	if len(declared) != len(BuiltinKinds) {
		t.Errorf("BuiltinKinds lists %d kinds, %d constants are declared", len(BuiltinKinds), len(declared))
	}
}

func TestCustomItemInsertedAndVersionedMerge(t *testing.T) {
	s := newMemStore()
	res := s.merge("A", custom("note", "k", 2, 100, "a2"))
	if len(res.Writes) != 1 || res.ChangedForClient {
		t.Fatalf("insert = %+v", res)
	}

	res = s.merge("B", custom("note", "k", 1, 999, "b1"))
	if len(res.Writes) != 0 || !res.ChangedForClient || len(res.ReturnKeys["note"]) != 1 {
		t.Errorf("lower version must lose and be returned: %+v", res)
	}
	if got := string(s.Get("note", "k").Payload); got != "a2" {
		t.Errorf("stored payload = %q after a lower version", got)
	}

	res = s.merge("B", custom("note", "k", 3, 1, "b3"))
	if len(res.Writes) != 1 || string(s.Get("note", "k").Payload) != "b3" {
		t.Errorf("higher version must win even with an older modified_at: %+v", res)
	}
}

func TestCustomItemEqualVersionNewerModifiedAtWins(t *testing.T) {
	s := newMemStore()
	s.merge("A", custom("note", "k", 1, 100, "old"))

	res := s.merge("B", custom("note", "k", 1, 200, "new"))
	if len(res.Writes) != 1 || string(s.Get("note", "k").Payload) != "new" {
		t.Fatalf("newer modified_at must win: %+v", res)
	}

	res = s.merge("A", custom("note", "k", 1, 100, "old"))
	if len(res.Writes) != 0 || !res.ChangedForClient || len(res.ReturnKeys["note"]) != 1 {
		t.Errorf("older modified_at must lose and be returned: %+v", res)
	}
}

func TestCustomItemFullTieKeepsStoredCopyAndReturnsItToTheUploader(t *testing.T) {
	s := newMemStore()
	s.merge("A", custom("note", "k", 1, 100, "a"))

	res := s.merge("B", custom("note", "k", 1, 100, "b"))
	if len(res.Writes) != 0 || !res.ChangedForClient || !slices.Equal(res.ReturnKeys["note"], []string{"k"}) {
		t.Errorf("full tie = %+v, want the stored copy returned", res)
	}
	if got := string(s.Get("note", "k").Payload); got != "a" {
		t.Errorf("stored payload = %q, want the stored copy", got)
	}
}

func TestCustomItemFullTieWithIdenticalPayloadChangesNothing(t *testing.T) {
	s := newMemStore()
	s.merge("A", custom("note", "k", 1, 100, "same"))

	res := s.merge("B", custom("note", "k", 1, 100, "same"))
	if len(res.Writes) != 0 || res.ChangedForClient || len(res.ReturnKeys) != 0 {
		t.Errorf("identical copy = %+v, want no write and nothing returned", res)
	}
}

func TestCategoryFullTieStillKeepsTheServerCopySilently(t *testing.T) {
	s := newMemStore()
	s.merge("A", category("uid:1", "Reading", 1))
	other := category("uid:1", "Reading", 1)
	other.Payload = []byte("different")

	res := s.merge("B", other)
	if len(res.Writes) != 0 || res.ChangedForClient || len(res.ReturnKeys) != 0 {
		t.Errorf("category tie = %+v, want the unchanged server-copy rule", res)
	}
}

func TestCustomItemModifiedAtIsNormalisedFromMilliseconds(t *testing.T) {
	s := newMemStore()
	s.merge("A", custom("note", "k", 1, 100, "old"))

	s.merge("B", custom("note", "k", 1, 200_000_000_000, "new"))
	if got := s.Get("note", "k"); string(got.Payload) != "new" || got.ModifiedAt != 200_000_000 {
		t.Errorf("stored = %+v, want the millisecond stamp read as seconds", got)
	}
}

func TestCustomItemsOfOneKindAreIndependentByKey(t *testing.T) {
	s := newMemStore()
	s.merge("A", custom("note", "a", 1, 1, "a"))
	res := s.merge("B", custom("note", "b", 1, 1, "b"))
	if len(res.Writes) != 1 || s.Get("note", "a") == nil || s.Get("note", "b") == nil {
		t.Errorf("both items must survive: %+v", res)
	}
}

func TestCustomItemIgnoresCategoryNameFallback(t *testing.T) {
	s := newMemStore()
	s.merge("A", &Item{Kind: "note", Key: "uid:1", Name: "Reading", Version: 1, Payload: []byte("a")})

	res := s.merge("B", &Item{Kind: "note", Key: "uid:2", Name: "Reading", Version: 1, Payload: []byte("b")})
	if len(res.Writes) != 1 || res.Writes[0].Key != "uid:2" {
		t.Errorf("same name must not alias another key: %+v", res)
	}
}

func TestCustomTombstoneOnlyYieldsToHigherVersion(t *testing.T) {
	s := newMemStore()
	s.merge("A", custom("note", "k", 2, 100, "a"))
	res := Merge(s, Request{DeviceID: "A", Tombstones: []Tombstone{{Kind: "note", Key: "k"}}})
	if len(res.Tombstones) != 1 {
		t.Fatalf("tombstones = %v", res.Tombstones)
	}
	s.apply(res, "A")

	cases := []struct {
		name       string
		version    int64
		modifiedAt int64
		resurrects bool
	}{
		{"older copy", 1, 50, false},
		{"same copy", 2, 100, false},
		{"equal version newer modified_at", 2, s.now + 1000, false},
		{"lower version newer modified_at", 1, s.now + 1000, false},
		{"higher version", 3, 1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := Merge(s, Request{DeviceID: "B", Items: []*Item{custom("note", "k", tc.version, tc.modifiedAt, "b")}})
			if got := len(res.Writes) == 1; got != tc.resurrects {
				t.Fatalf("writes = %v, resurrects = %v, want %v", res.Writes, got, tc.resurrects)
			}
			if !tc.resurrects && (!res.ChangedForClient || len(res.ReturnKeys["note"]) != 1) {
				t.Errorf("the tombstone must be returned to the stale device: %+v", res)
			}
		})
	}
}

func TestCustomTombstoneOfUnknownOrDeletedKeyIsNoop(t *testing.T) {
	s := newMemStore()
	res := Merge(s, Request{DeviceID: "B", Tombstones: []Tombstone{{Kind: "note", Key: "missing"}}})
	if len(res.Tombstones) != 0 {
		t.Errorf("unknown key tombstone = %v", res.Tombstones)
	}

	s.merge("A", custom("note", "k", 1, 1, "a"))
	res = Merge(s, Request{DeviceID: "B", Tombstones: []Tombstone{{Kind: "note", Key: "k"}}})
	s.apply(res, "B")
	res = Merge(s, Request{DeviceID: "C", Tombstones: []Tombstone{{Kind: "note", Key: "k"}}})
	if len(res.Tombstones) != 0 {
		t.Errorf("second tombstone of one key = %v", res.Tombstones)
	}
}

func TestCustomItemIsNotASectionKind(t *testing.T) {
	if IsSectionKind("note") {
		t.Error("a client-defined kind must not be a section kind")
	}
}
