package domain

import "time"

type SyncLogKind string

const (
	SyncLogKindFull  SyncLogKind = "full"
	SyncLogKindDelta SyncLogKind = "delta"
)

type SyncLogStatus string

const (
	SyncLogStatusSuccess    SyncLogStatus = "success"
	SyncLogStatusFailed     SyncLogStatus = "failed"
	SyncLogStatusError      SyncLogStatus = "error"
	SyncLogStatusCancelled  SyncLogStatus = "cancelled"
	SyncLogStatusUnreported SyncLogStatus = "unreported"
)

const (
	SyncLogLimit           = 200
	SyncLogMaxMessageRunes = 500
	SyncLogDefaultPageSize = 25
	SyncLogMaxPageSize     = 100
)

type SyncLogFilter string

const (
	SyncLogFilterAll     SyncLogFilter = "all"
	SyncLogFilterChanges SyncLogFilter = "changes"
	SyncLogFilterFailed  SyncLogFilter = "failed"
)

type SyncChanges struct {
	MangaAdded        int `json:"manga_added"`
	MangaChanged      int `json:"manga_changed"`
	MangaRemoved      int `json:"manga_removed"`
	ChaptersAdded     int `json:"chapters_added"`
	ChaptersChanged   int `json:"chapters_changed"`
	ChaptersRemoved   int `json:"chapters_removed"`
	ChaptersRead      int `json:"chapters_read"`
	CategoriesAdded   int `json:"categories_added"`
	CategoriesChanged int `json:"categories_changed"`
	CategoriesRemoved int `json:"categories_removed"`
	CategoriesRenamed int `json:"categories_renamed"`
	HistoryChanged    int `json:"history_changed"`
	OtherChanged      int `json:"other_changed"`
}

func (c SyncChanges) Plus(o SyncChanges) SyncChanges {
	return SyncChanges{
		MangaAdded:        c.MangaAdded + o.MangaAdded,
		MangaChanged:      c.MangaChanged + o.MangaChanged,
		MangaRemoved:      c.MangaRemoved + o.MangaRemoved,
		ChaptersAdded:     c.ChaptersAdded + o.ChaptersAdded,
		ChaptersChanged:   c.ChaptersChanged + o.ChaptersChanged,
		ChaptersRemoved:   c.ChaptersRemoved + o.ChaptersRemoved,
		ChaptersRead:      c.ChaptersRead + o.ChaptersRead,
		CategoriesAdded:   c.CategoriesAdded + o.CategoriesAdded,
		CategoriesChanged: c.CategoriesChanged + o.CategoriesChanged,
		CategoriesRemoved: c.CategoriesRemoved + o.CategoriesRemoved,
		CategoriesRenamed: c.CategoriesRenamed + o.CategoriesRenamed,
		HistoryChanged:    c.HistoryChanged + o.HistoryChanged,
		OtherChanged:      c.OtherChanged + o.OtherChanged,
	}
}

type SyncLogEntry struct {
	ID            int64         `json:"id"`
	DeviceID      string        `json:"device_id"`
	DeviceName    string        `json:"device_name"`
	Protocol      string        `json:"protocol"`
	Kind          SyncLogKind   `json:"kind"`
	Status        SyncLogStatus `json:"status"`
	Message       string        `json:"message"`
	StartedAt     time.Time     `json:"started_at"`
	FinishedAt    time.Time     `json:"finished_at"`
	DurationMS    int64         `json:"duration_ms"`
	UploadedItems int           `json:"uploaded_items"`
	SentItems     int           `json:"sent_items"`
	BytesReceived int64         `json:"bytes_received"`
	Changes       SyncChanges   `json:"changes"`
}

type SyncLogQuery struct {
	Limit  int
	Before int64
	Filter SyncLogFilter
}

type SyncLogPage struct {
	Entries    []SyncLogEntry `json:"entries"`
	NextBefore *int64         `json:"next_before"`
}

type OpenSync struct {
	DeviceID      string
	DeviceName    string
	Protocol      string
	Kind          SyncLogKind
	StartedAt     time.Time
	LastActiveAt  time.Time
	UploadedItems int
	SentItems     int
	BytesReceived int64
	Changes       SyncChanges
}
