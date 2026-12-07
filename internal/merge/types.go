// Package merge implements the server-side sync merge on a generic item model.
// It never inspects payloads, so the same rules serve plaintext and encrypted items.
package merge

import (
	"fmt"
	"slices"
	"strings"
)

type Kind string

const (
	KindManga       Kind = "manga"
	KindChapter     Kind = "chapter"
	KindCategory    Kind = "category"
	KindHistory     Kind = "history"
	KindSource      Kind = "source"
	KindAppPref     Kind = "app_pref"
	KindSourcePref  Kind = "source_pref"
	KindExtStore    Kind = "ext_store"
	KindSavedSearch Kind = "saved_search"
	KindExtra       Kind = "extra"    // unknown top-level Backup fields, single item
	KindTracking    Kind = "tracking" // a tracker unlink: only ever stored as a deletion, the entries live in the manga
	ExtraItemKey         = "extra"
)

const (
	maxKindLen      = 64
	maxKeyLen       = 4096
	maxClientKeyLen = 1024
)

var BuiltinKinds = []Kind{
	KindManga, KindChapter, KindCategory, KindHistory, KindSource, KindAppPref,
	KindSourcePref, KindExtStore, KindSavedSearch, KindExtra, KindTracking,
}

func IsCustomKind(k Kind) bool {
	name := string(k)
	if name == "" || len(name) > maxKindLen || name[0] < 'a' || name[0] > 'z' || slices.Contains(BuiltinKinds, k) {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

func ValidKey(kind Kind, key string) bool {
	return KeyProblem(kind, key) == ""
}

func KeyProblem(kind Kind, key string) string {
	limit := maxKeyLen
	if IsCustomKind(kind) {
		limit = maxClientKeyLen
	}
	switch {
	case key == "":
		return "the key is empty"
	case len(key) > limit:
		return fmt.Sprintf("the key is longer than %d bytes", limit)
	case strings.ContainsRune(key, 0):
		return "the key contains a NUL byte"
	}
	return ""
}

func ParseKind(name string) (Kind, bool) {
	kind := Kind(name)
	if slices.Contains(BuiltinKinds, kind) || IsCustomKind(kind) {
		return kind, true
	}
	return "", false
}

// SectionKinds have no version; on conflict the client wins.
var SectionKinds = []Kind{KindSource, KindAppPref, KindSourcePref, KindExtStore, KindSavedSearch, KindExtra}

func IsSectionKind(k Kind) bool {
	for _, s := range SectionKinds {
		if s == k {
			return true
		}
	}
	return false
}

type Item struct {
	Kind      Kind
	Key       string
	ParentKey string // chapter -> manga key, source_pref -> source key
	Name      string // category display name, used for the uid-less fallback match
	Version   int64
	// ModifiedAt breaks equal-version ties (clients that never bump Version would
	// otherwise be stuck at "first write wins forever"). Extracted by the adapter so the
	// merge itself still never inspects payloads.
	ModifiedAt int64
	Deleted    bool
	Refs       []string // manga -> category keys
	Payload    []byte

	// set by the store
	Seq          int64
	OriginDevice string
}

// Store is what the merge needs to know about the server side for the keys in a request.
type Store interface {
	// Get returns the stored item or nil.
	Get(kind Kind, key string) *Item
	// CategoryByName returns a live or tombstoned category with that name, or nil.
	CategoryByName(name string) *Item
	// SameContent ignores modification timestamps.
	SameContent(a, b *Item) bool
}

type Tombstone struct {
	Kind Kind
	Key  string
	At   int64
}

type Request struct {
	DeviceID   string
	Items      []*Item
	Tombstones []Tombstone
}

type Result struct {
	// Writes are the items to upsert; the store assigns Seq and OriginDevice.
	Writes []*Item
	// Tombstones are items to mark deleted.
	Tombstones []Tombstone
	// ReturnKeys are items the client must receive because the server version won.
	ReturnKeys map[Kind][]string
	// ChangedForClient is true when the client's state differs from the server's after the merge.
	ChangedForClient bool
}

func PrintableKindName(name string) bool {
	if name == "" || len(name) > maxKindLen {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}
