package domain

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/SyncYomi/SyncYomi/internal/merge"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrInvalidDeviceName = errors.New("invalid device name")
)

const MaxDeviceLabelRunes = 64

type SyncHistoryEntry struct {
	ID        int       `json:"id"`
	ETag      string    `json:"etag"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

type SyncDevice struct {
	ID          int       `json:"id"`
	DeviceID    string    `json:"device_id"`
	DeviceName  string    `json:"device_name"`
	DisplayName string    `json:"display_name"`
	AppName     string    `json:"app_name"`
	AppVersion  string    `json:"app_version"`
	LastSeen    time.Time `json:"last_seen"`
	LastEvent   string    `json:"last_event"`
	LastStatus  string    `json:"last_status"`
	LastMessage string    `json:"last_message"`
	Protocol    string    `json:"protocol"`
	Cursor      int64     `json:"cursor"`
	CreatedAt   time.Time `json:"created_at"`
}

type SyncStatus struct {
	LastSyncedAt  *time.Time `json:"last_synced_at"`
	LastEventAt   *time.Time `json:"last_event_at"`
	LastEvent     string     `json:"last_event"`
	LastStatus    string     `json:"last_status"`
	LastDevice    string     `json:"last_device"`
	LastMessage   string     `json:"last_message"`
	LastProtocol  string     `json:"last_protocol"`
	DataSize      int64      `json:"data_size"`
	DataUpdatedAt *time.Time `json:"data_updated_at"`
	Seq           int64      `json:"seq"`
	MangaCount    int64      `json:"manga_count"`
	ChapterCount  int64      `json:"chapter_count"`
	CategoryCount int64      `json:"category_count"`
	HistoryLimit  int        `json:"history_limit"`

	PayloadDueAt           *time.Time `json:"payload_due_at"`
	PayloadIntervalSeconds int64      `json:"payload_interval_seconds"`

	Syncing int `json:"syncing"`
}

type DeviceInfo struct {
	ID         string
	Name       string
	AppName    string
	AppVersion string
}

func (d DeviceInfo) Key() string {
	if d.ID != "" {
		return d.ID
	}
	return d.Name
}

func isUnsafeLabelRune(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || unicode.In(r, unicode.Zl, unicode.Zp)
}

func hasVisibleRune(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return !unicode.IsSpace(r) && !unicode.Is(unicode.Cf, r)
	})
}

func CleanDeviceLabel(s string) string {
	s = strings.Map(func(r rune) rune {
		if isUnsafeLabelRune(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.TrimSpace(s)
	if !hasVisibleRune(s) {
		return ""
	}
	if utf8.RuneCountInString(s) > MaxDeviceLabelRunes {
		s = strings.TrimSpace(string([]rune(s)[:MaxDeviceLabelRunes]))
	}
	return s
}

func NormalizeDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > MaxDeviceLabelRunes || strings.ContainsFunc(name, isUnsafeLabelRune) {
		return "", ErrInvalidDeviceName
	}
	if name != "" && !hasVisibleRune(name) {
		return "", ErrInvalidDeviceName
	}
	return name, nil
}

type SyncRepo interface {
	GetSyncDataETag(ctx context.Context, apiKey string) (*string, error)
	GetSyncDataAndETag(ctx context.Context, apiKey string) ([]byte, *string, error)
	SetSyncData(ctx context.Context, apiKey string, data []byte) (*string, error)
	SetSyncDataIfMatch(ctx context.Context, apiKey string, etag string, data []byte) (*string, error)

	ListHistory(ctx context.Context, apiKey string) ([]SyncHistoryEntry, error)
	GetHistoryData(ctx context.Context, apiKey string, id int) ([]byte, error)

	TouchDevice(ctx context.Context, apiKey string, dev DeviceInfo, event, status, message, protocol string) error
	ListDevices(ctx context.Context, apiKey string) ([]SyncDevice, error)
	DeleteDevice(ctx context.Context, apiKey string, id int) error
	RenameDevice(ctx context.Context, apiKey string, id int, name string) (*SyncDevice, error)

	UpsertStatus(ctx context.Context, apiKey string, st SyncStatus) error
	GetStatus(ctx context.Context, apiKey string) (*SyncStatus, error)

	InsertSyncLog(ctx context.Context, apiKey string, entry SyncLogEntry) error
	ListSyncLog(ctx context.Context, apiKey string, query SyncLogQuery) (*SyncLogPage, error)
}

type RenderCache struct {
	Data        []byte
	ETag        string
	RenderedSeq *int64
}

type RawBlob struct {
	Data    []byte
	ETag    string
	Seq     int64
	Pending bool
}

type RawState struct {
	ETag    string
	Seq     int64
	Pending bool
}

type RenderState struct {
	ETag        string
	RenderedSeq *int64
}

type DeviceCursor struct {
	Device   DeviceInfo
	Cursor   int64
	Protocol string
}

type SyncStoreTx interface {
	SyncStoreReader
	Apply(ctx context.Context, res *merge.Result, device string) (int64, int, error)
	SetRenderCache(ctx context.Context, data []byte, etag string, seq int64) error
	MarkRendered(ctx context.Context, seq int64) error
	SetRawBlob(ctx context.Context, data []byte, etag string, seq int64, pending bool) error
	MarkRawCurrent(ctx context.Context, seq int64) error
	Clear(ctx context.Context) error
	SetDeviceCursor(ctx context.Context, dc DeviceCursor) error
}

type ItemRef struct {
	Kind      merge.Kind
	Key       string
	ParentKey string
	Seq       int64
	Deleted   bool
}

type SyncStoreReader interface {
	Seq() int64
	Exists() bool
	RawBlob(ctx context.Context) (*RawBlob, error)
	RawState(ctx context.Context) (*RawState, error)
	RenderState(ctx context.Context) (*RenderState, error)
	RenderCache(ctx context.Context) (*RenderCache, error)
	GetItems(ctx context.Context, kind merge.Kind, keys []string) (map[string]*merge.Item, error)
	Categories(ctx context.Context) ([]*merge.Item, error)
	CountOfKind(ctx context.Context, kind merge.Kind) (int, error)
	LiveItemRefsOfKind(ctx context.Context, kind merge.Kind) ([]ItemRef, error)
	ChildRefsOf(ctx context.Context, mangaKeys []string) ([]ItemRef, error)
	ItemsOfKind(ctx context.Context, kind merge.Kind) ([]*merge.Item, error)
	ItemsOfCustomKinds(ctx context.Context) ([]*merge.Item, error)
	AllItems(ctx context.Context) ([]*merge.Item, error)
	ItemsSince(ctx context.Context, seq int64) ([]*merge.Item, error)
	ItemsByKeys(ctx context.Context, keys map[merge.Kind][]string) ([]*merge.Item, error)
	ChildrenOf(ctx context.Context, mangaKeys []string) ([]*merge.Item, error)
}

type SyncStore interface {
	Tx(ctx context.Context, apiKey string, fn func(tx SyncStoreTx) error) error
	ReadTx(ctx context.Context, apiKey string, fn func(tx SyncStoreReader) error) error
}
