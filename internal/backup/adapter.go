package backup

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

const keySep = "\x1f"

func CategoryKey(c *pb.BackupCategory) string {
	if c.Uid != 0 {
		return "uid:" + strconv.FormatInt(c.Uid, 10)
	}
	return "name:" + c.Name
}

func ChapterKey(mangaKey, url string) string {
	return mangaKey + keySep + url
}

func HistoryKey(mangaKey, url string) string {
	return ChapterKey(mangaKey, url)
}

func SourcePrefKey(sourceKey, prefKey string) string {
	return sourceKey + keySep + prefKey
}

func SavedSearchKey(s *pb.BackupSavedSearch) string {
	return s.Name + "|" + strconv.FormatInt(s.Source, 10)
}

func Split(b *pb.Backup) ([]*merge.Item, error) {
	items, _, err := split(b, true)
	return items, err
}

func SplitDroppingInvalid(b *pb.Backup) ([]*merge.Item, int, error) {
	return split(b, false)
}

func split(b *pb.Backup, strict bool) ([]*merge.Item, int, error) {
	var items []*merge.Item
	dropped := 0

	orderToKey := map[int64]string{}
	for _, c := range b.BackupCategories {
		key := CategoryKey(c)
		orderToKey[c.Order] = key
		payload, err := encodeMsg(c)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, &merge.Item{Kind: merge.KindCategory, Key: key, Name: c.Name, Version: c.Version, ModifiedAt: c.GetLastModifiedAt(), Payload: payload})
	}

	for _, m := range b.BackupManga {
		if m.Url == "" {
			continue
		}
		key := MangaKey(m.Source, m.Url)
		var refs []string
		for _, order := range m.Categories {
			if k, ok := orderToKey[order]; ok {
				refs = append(refs, k)
			}
		}
		stripped := proto.Clone(m).(*pb.BackupManga)
		stripped.Chapters = nil
		stripped.History = nil
		stripped.Categories = nil
		payload, err := encodeMsg(stripped)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, &merge.Item{Kind: merge.KindManga, Key: key, Version: m.Version, ModifiedAt: m.GetLastModifiedAt(), Refs: refs, Payload: payload})

		for _, ch := range m.Chapters {
			if ch.Url == "" {
				continue
			}
			payload, err := encodeMsg(ch)
			if err != nil {
				return nil, 0, err
			}
			items = append(items, &merge.Item{Kind: merge.KindChapter, Key: ChapterKey(key, ch.Url), ParentKey: key, Version: ch.Version, ModifiedAt: ch.GetLastModifiedAt(), Payload: payload})
		}

		for _, h := range m.History {
			if h.Url == "" {
				continue
			}
			payload, err := encodeMsg(h)
			if err != nil {
				return nil, 0, err
			}
			items = append(items, &merge.Item{Kind: merge.KindHistory, Key: HistoryKey(key, h.Url), ParentKey: key, ModifiedAt: h.LastRead, Payload: payload})
		}
	}

	for _, s := range b.BackupSources {
		payload, err := encodeMsg(s)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, &merge.Item{Kind: merge.KindSource, Key: strconv.FormatInt(s.SourceId, 10), Payload: payload})
	}
	for _, p := range b.BackupPreferences {
		payload, err := encodeMsg(p)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, &merge.Item{Kind: merge.KindAppPref, Key: p.Key, Payload: payload})
	}
	for _, sp := range b.BackupSourcePreferences {
		for _, p := range sp.Prefs {
			payload, err := encodeMsg(p)
			if err != nil {
				return nil, 0, err
			}
			items = append(items, &merge.Item{Kind: merge.KindSourcePref, Key: SourcePrefKey(sp.SourceKey, p.Key), ParentKey: sp.SourceKey, Payload: payload})
		}
	}
	for _, e := range b.BackupExtensionStores {
		payload, err := encodeMsg(e)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, &merge.Item{Kind: merge.KindExtStore, Key: e.IndexUrl, Payload: payload})
	}
	for _, s := range b.BackupSavedSearches {
		payload, err := encodeMsg(s)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, &merge.Item{Kind: merge.KindSavedSearch, Key: SavedSearchKey(s), Payload: payload})
	}
	for _, it := range b.Items {
		if err := checkClientItem(it); err != nil {
			if strict {
				return nil, 0, err
			}
			dropped++
			continue
		}
		items = append(items, &merge.Item{
			Kind: merge.Kind(it.Kind), Key: it.Key, Version: it.Version, ModifiedAt: it.ModifiedAt,
			Payload: append([]byte{}, it.Payload...),
		})
	}
	if extra := withoutEnvelopeFields(b.ProtoReflect().GetUnknown()); len(extra) > 0 {
		items = append(items, &merge.Item{Kind: merge.KindExtra, Key: merge.ExtraItemKey, Payload: extra})
	}

	return dedupe(items), dropped, nil
}

type InvalidItemError struct{ Reason string }

func (e *InvalidItemError) Error() string { return "invalid client-defined item: " + e.Reason }

func checkClientItem(it *pb.BackupSyncItem) error {
	kind := merge.Kind(it.Kind)
	switch {
	case slices.Contains(merge.BuiltinKinds, kind):
		return &InvalidItemError{Reason: fmt.Sprintf("kind %q is built-in", it.Kind)}
	case !merge.IsCustomKind(kind):
		return &InvalidItemError{Reason: "invalid kind" + quotedIfSafe(it.Kind)}
	}
	if problem := merge.KeyProblem(kind, it.Key); problem != "" {
		return &InvalidItemError{Reason: fmt.Sprintf("kind %q: %s", it.Kind, problem)}
	}
	return nil
}

func quotedIfSafe(kind string) string {
	if !merge.PrintableKindName(kind) {
		return ""
	}
	return fmt.Sprintf(" %q", kind)
}

const (
	deletionsFieldNumber protowire.Number = 11000
	itemsFieldNumber     protowire.Number = 11001
)

func withoutEnvelopeFields(unknown []byte) []byte {
	var kept []byte
	for rest := unknown; len(rest) > 0; {
		num, _, n := protowire.ConsumeField(rest)
		if n < 0 {
			return kept
		}
		if num != deletionsFieldNumber && num != itemsFieldNumber {
			kept = append(kept, rest[:n]...)
		}
		rest = rest[n:]
	}
	return kept
}

func dedupe(items []*merge.Item) []*merge.Item {
	type id struct {
		kind merge.Kind
		key  string
	}
	index := make(map[id]int, len(items))
	out := items[:0]
	for _, it := range items {
		k := id{it.Kind, it.Key}
		if i, ok := index[k]; ok {
			cur := out[i]
			if it.Version > cur.Version || (it.Version == cur.Version && merge.NormalizeTimestamp(it.ModifiedAt) >= merge.NormalizeTimestamp(cur.ModifiedAt)) {
				out[i] = it
			}
			continue
		}
		index[k] = len(out)
		out = append(out, it)
	}
	return out
}

func Render(items []*merge.Item) (*pb.Backup, error) {
	b := &pb.Backup{}

	var categories []*pb.BackupCategory
	keyToOrder := map[string]int64{}
	for _, it := range items {
		if it.Kind != merge.KindCategory || it.Deleted {
			continue
		}
		c := &pb.BackupCategory{}
		if err := proto.Unmarshal(it.Payload, c); err != nil {
			return nil, fmt.Errorf("decode category: %w", err)
		}
		if strings.HasPrefix(it.Key, "uid:") {
			if uid, err := strconv.ParseInt(strings.TrimPrefix(it.Key, "uid:"), 10, 64); err == nil && uid != 0 {
				c.Uid = uid
			}
		}
		categories = append(categories, c)
		keyToOrder[it.Key] = c.Order
	}
	sort.SliceStable(categories, func(i, j int) bool { return categories[i].Order < categories[j].Order })
	for _, c := range categories {
		keyToOrder[CategoryKey(c)] = c.Order
	}
	b.BackupCategories = categories

	chaptersByManga := map[string][]*pb.BackupChapter{}
	for _, it := range items {
		if it.Kind != merge.KindChapter || it.Deleted {
			continue
		}
		ch := &pb.BackupChapter{}
		if err := proto.Unmarshal(it.Payload, ch); err != nil {
			return nil, fmt.Errorf("decode chapter: %w", err)
		}
		chaptersByManga[it.ParentKey] = append(chaptersByManga[it.ParentKey], ch)
	}

	historyByManga := map[string][]*pb.BackupHistory{}
	for _, it := range items {
		if it.Kind != merge.KindHistory || it.Deleted {
			continue
		}
		h := &pb.BackupHistory{}
		if err := proto.Unmarshal(it.Payload, h); err != nil {
			return nil, fmt.Errorf("decode history: %w", err)
		}
		historyByManga[it.ParentKey] = append(historyByManga[it.ParentKey], h)
	}

	sourcesSeen := map[int64]bool{}
	var mangaSources []int64
	for _, it := range items {
		if it.Kind != merge.KindManga || it.Deleted {
			continue
		}
		m := &pb.BackupManga{}
		if err := proto.Unmarshal(it.Payload, m); err != nil {
			return nil, fmt.Errorf("decode manga: %w", err)
		}
		m.Categories = nil
		for _, ref := range it.Refs {
			if order, ok := keyToOrder[ref]; ok {
				m.Categories = append(m.Categories, order)
			}
		}
		chapters := chaptersByManga[it.Key]
		sort.SliceStable(chapters, func(i, j int) bool {
			if chapters[i].SourceOrder != chapters[j].SourceOrder {
				return chapters[i].SourceOrder < chapters[j].SourceOrder
			}
			return chapters[i].Url < chapters[j].Url
		})
		m.Chapters = chapters
		m.History = newestHistory(m.History, historyByManga[it.Key])
		b.BackupManga = append(b.BackupManga, m)
		if !sourcesSeen[m.Source] {
			sourcesSeen[m.Source] = true
			mangaSources = append(mangaSources, m.Source)
		}
	}

	sourceListed := map[int64]bool{}
	sourcePrefs := map[string]*pb.BackupSourcePreferences{}
	var sourcePrefOrder []string
	var extra []byte
	for _, it := range items {
		if it.Deleted {
			continue
		}
		switch it.Kind {
		case merge.KindSource:
			s := &pb.BackupSource{}
			if err := proto.Unmarshal(it.Payload, s); err != nil {
				return nil, fmt.Errorf("decode source: %w", err)
			}
			sourceListed[s.SourceId] = true
			b.BackupSources = append(b.BackupSources, s)
		case merge.KindAppPref:
			p := &pb.BackupPreference{}
			if err := proto.Unmarshal(it.Payload, p); err != nil {
				return nil, fmt.Errorf("decode preference: %w", err)
			}
			b.BackupPreferences = append(b.BackupPreferences, p)
		case merge.KindSourcePref:
			p := &pb.BackupPreference{}
			if err := proto.Unmarshal(it.Payload, p); err != nil {
				return nil, fmt.Errorf("decode source preference: %w", err)
			}
			group, ok := sourcePrefs[it.ParentKey]
			if !ok {
				group = &pb.BackupSourcePreferences{SourceKey: it.ParentKey}
				sourcePrefs[it.ParentKey] = group
				sourcePrefOrder = append(sourcePrefOrder, it.ParentKey)
			}
			group.Prefs = append(group.Prefs, p)
		case merge.KindExtStore:
			e := &pb.BackupExtensionStore{}
			if err := proto.Unmarshal(it.Payload, e); err != nil {
				return nil, fmt.Errorf("decode extension store: %w", err)
			}
			b.BackupExtensionStores = append(b.BackupExtensionStores, e)
		case merge.KindSavedSearch:
			s := &pb.BackupSavedSearch{}
			if err := proto.Unmarshal(it.Payload, s); err != nil {
				return nil, fmt.Errorf("decode saved search: %w", err)
			}
			b.BackupSavedSearches = append(b.BackupSavedSearches, s)
		case merge.KindExtra:
			extra = it.Payload
		default:
			if merge.IsCustomKind(it.Kind) {
				b.Items = append(b.Items, &pb.BackupSyncItem{
					Kind: string(it.Kind), Key: it.Key, Version: it.Version, ModifiedAt: it.ModifiedAt, Payload: it.Payload,
				})
			}
		}
	}
	slices.SortFunc(b.Items, func(a, c *pb.BackupSyncItem) int {
		return cmp.Or(strings.Compare(a.Kind, c.Kind), strings.Compare(a.Key, c.Key))
	})
	for _, key := range sourcePrefOrder {
		b.BackupSourcePreferences = append(b.BackupSourcePreferences, sourcePrefs[key])
	}
	for _, id := range mangaSources {
		if !sourceListed[id] {
			b.BackupSources = append(b.BackupSources, &pb.BackupSource{SourceId: id})
		}
	}
	if extra = withoutEnvelopeFields(extra); len(extra) > 0 {
		b.ProtoReflect().SetUnknown(extra)
	}

	return b, nil
}

func DeletedItems(items []*merge.Item) []*pb.BackupDeletedItem {
	var out []*pb.BackupDeletedItem
	for _, it := range items {
		if !it.Deleted {
			continue
		}
		out = append(out, &pb.BackupDeletedItem{Kind: string(it.Kind), Key: it.Key, Seq: it.Seq, At: it.ModifiedAt})
	}
	slices.SortFunc(out, func(a, b *pb.BackupDeletedItem) int {
		if c := strings.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out
}

func newestHistory(embedded, items []*pb.BackupHistory) []*pb.BackupHistory {
	if len(embedded) == 0 {
		return sortedHistory(items)
	}
	byURL := make(map[string]*pb.BackupHistory, len(embedded)+len(items))
	for _, h := range slices.Concat(embedded, items) {
		if cur, ok := byURL[h.Url]; !ok || h.LastRead > cur.LastRead {
			byURL[h.Url] = h
		}
	}
	return sortedHistory(slices.Collect(maps.Values(byURL)))
}

func sortedHistory(history []*pb.BackupHistory) []*pb.BackupHistory {
	slices.SortFunc(history, func(a, b *pb.BackupHistory) int { return strings.Compare(a.Url, b.Url) })
	return history
}

func encodeMsg(m proto.Message) ([]byte, error) {
	return proto.MarshalOptions{Deterministic: true}.Marshal(m)
}

func SameContent(kind merge.Kind, a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	var ma, mb proto.Message
	switch kind {
	case merge.KindManga:
		ma, mb = &pb.BackupManga{}, &pb.BackupManga{}
	case merge.KindChapter:
		ma, mb = &pb.BackupChapter{}, &pb.BackupChapter{}
	case merge.KindCategory:
		ma, mb = &pb.BackupCategory{}, &pb.BackupCategory{}
	default:
		return false
	}
	if proto.Unmarshal(a, ma) != nil || proto.Unmarshal(b, mb) != nil {
		return false
	}
	clearTimestamps(ma)
	clearTimestamps(mb)
	return proto.Equal(ma, mb)
}

func clearTimestamps(m proto.Message) {
	switch m := m.(type) {
	case *pb.BackupManga:
		m.LastModifiedAt, m.FavoriteModifiedAt = 0, nil
		m.History = nil
	case *pb.BackupChapter:
		m.LastModifiedAt = 0
	case *pb.BackupCategory:
		m.LastModifiedAt = 0
		m.Uid = 0
	}
}

func MangaKeyParts(key string) (int64, string, bool) {
	i := strings.IndexByte(key, '|')
	if i < 0 {
		return 0, "", false
	}
	source, err := strconv.ParseInt(key[:i], 10, 64)
	if err != nil {
		return 0, "", false
	}
	return source, key[i+1:], true
}

func IsUnnamedSource(it *merge.Item) bool {
	if it.Kind != merge.KindSource {
		return false
	}
	source := &pb.BackupSource{}
	return proto.Unmarshal(it.Payload, source) == nil && strings.TrimSpace(source.Name) == ""
}
