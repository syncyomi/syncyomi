package merge

import (
	"bytes"
	"strings"
)

// Merge applies the client's items to the store state and decides what to write and what to send back. Absence never means deletion: only explicit tombstones delete.
//
// Rules (same as TachiyomiSY's client merge, minus the absence inference):
//   - versioned kinds (manga, chapter, category): higher version wins; on a version tie the
//     newer ModifiedAt wins, and only a full tie keeps the server copy
//   - history entries never carry a version, so the newer ModifiedAt (last read) wins
//   - section kinds: client wins on conflict
//   - client-only -> insert; server-only -> not touched here, returned by the delta
func Merge(store Store, req Request) *Result {
	res := &Result{ReturnKeys: map[Kind][]string{}}
	m := &merger{store: store, req: req, res: res, emitted: map[tombstoneKey]struct{}{}}

	// every ingested item passes through here, so this is the one place ModifiedAt gets its
	// unit: a future ingestion path cannot skip it. Stored items are already seconds.
	for _, it := range req.Items {
		it.ModifiedAt = NormalizeTimestamp(it.ModifiedAt)
	}

	for _, tb := range req.Tombstones {
		m.tombstone(tb.Kind, tb.Key, NormalizeTimestamp(tb.At))
	}
	for _, it := range req.Items {
		if it.Kind == KindCategory {
			m.category(it)
		}
	}
	for _, it := range req.Items {
		switch it.Kind {
		case KindCategory:
		case KindManga, KindChapter, KindHistory:
			m.versioned(it)
		default:
			switch {
			case IsSectionKind(it.Kind):
				m.section(it)
			case IsCustomKind(it.Kind):
				m.custom(it)
			}
		}
	}

	return res
}

type merger struct {
	store Store
	req   Request
	res   *Result
	// remapped category keys: client key -> canonical server key (name fallback)
	catKeys map[string]string
	emitted map[tombstoneKey]struct{}
}

type tombstoneKey struct {
	kind Kind
	key  string
}

// tombstone resolves a name-keyed category deletion to the row another device stored under its uid.
func (m *merger) tombstone(kind Kind, key string, at int64) {
	if kind == KindCategory && m.store.Get(kind, key) == nil {
		if name, ok := strings.CutPrefix(key, "name:"); ok {
			if byName := m.store.CategoryByName(name); byName != nil {
				key = byName.Key
			}
		}
	}
	if _, ok := m.emitted[tombstoneKey{kind, key}]; ok {
		return
	}
	if cur := m.store.Get(kind, key); cur != nil && !cur.Deleted {
		m.res.Tombstones = append(m.res.Tombstones, Tombstone{Kind: kind, Key: key, At: at})
		m.emitted[tombstoneKey{kind, key}] = struct{}{}
	}
}

func (m *merger) category(it *Item) {
	cur := m.store.Get(KindCategory, it.Key)
	if cur == nil && it.Name != "" {
		if byName := m.store.CategoryByName(it.Name); byName != nil {
			cur = byName
			m.remapCategory(it.Key, byName.Key)
			it.Key = byName.Key
		}
	}

	m.byVersion(it, cur, false)
}

func (m *merger) custom(it *Item) {
	m.byVersion(it, m.store.Get(it.Kind, it.Key), true)
}

func (m *merger) byVersion(it, cur *Item, returnFullTie bool) {
	switch {
	case cur == nil:
		m.write(it)
	case cur.Deleted:
		if it.Version > cur.Version {
			m.write(it)
		} else {
			m.returnItem(cur)
		}
	case it.Version > cur.Version:
		m.write(it)
	case it.Version < cur.Version:
		m.returnItem(cur)
	default:
		m.tiebreak(it, cur, returnFullTie)
	}
}

func (m *merger) remapCategory(from, to string) {
	if m.catKeys == nil {
		m.catKeys = map[string]string{}
	}
	m.catKeys[from] = to
}

func (m *merger) versioned(it *Item) {
	if it.Kind == KindManga && len(it.Refs) > 0 && m.catKeys != nil {
		for i, ref := range it.Refs {
			if to, ok := m.catKeys[ref]; ok {
				it.Refs[i] = to
			}
		}
	}

	cur := m.store.Get(it.Kind, it.Key)
	switch {
	case cur == nil:
		m.write(it)
	case cur.Deleted:
		if it.Version > cur.Version || it.ModifiedAt > cur.ModifiedAt {
			m.write(it)
		} else {
			m.returnItem(cur)
		}
	case it.Version > cur.Version:
		m.write(it)
	case it.Version < cur.Version:
		m.returnItem(cur)
	default:
		m.tiebreak(it, cur, false)
	}
}

// tiebreak resolves an equal-version conflict by ModifiedAt. Clients whose SQL triggers
// bump Version never land here with a real difference, but clients that leave Version at
// zero (v1-era builds) rely on this to propagate anything after their first upload.
func (m *merger) tiebreak(it, cur *Item, returnFullTie bool) {
	// a restore re-uploading what it received differs only by timestamp
	if m.store.SameContent(it, cur) {
		return
	}
	switch {
	case it.ModifiedAt > cur.ModifiedAt:
		m.write(it)
	case it.ModifiedAt < cur.ModifiedAt, returnFullTie:
		m.returnItem(cur)
	}
	// full tie: server keeps its copy
}

func (m *merger) section(it *Item) {
	cur := m.store.Get(it.Kind, it.Key)
	if cur == nil || !bytes.Equal(it.Payload, cur.Payload) {
		m.write(it)
	}
}

func (m *merger) write(it *Item) {
	m.res.Writes = append(m.res.Writes, it)
}

func (m *merger) returnItem(cur *Item) {
	m.res.ReturnKeys[cur.Kind] = append(m.res.ReturnKeys[cur.Kind], cur.Key)
	m.res.ChangedForClient = true
}
