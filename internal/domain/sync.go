package domain

import (
	"context"
	"errors"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/merge"
)

var ErrNotFound = errors.New("not found")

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
}

type DeviceInfo struct {
	ID   string
	Name string
}

func (d DeviceInfo) Key() string {
	if d.ID != "" {
		return d.ID
	}
	return d.Name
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

	UpsertStatus(ctx context.Context, apiKey string, st SyncStatus) error
	GetStatus(ctx context.Context, apiKey string) (*SyncStatus, error)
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

type DeviceCursor struct {
	Device   DeviceInfo
	Cursor   int64
	Protocol string
}

type SyncStoreTx interface {
	Seq() int64
	Exists() bool
	GetItems(ctx context.Context, kind merge.Kind, keys []string) (map[string]*merge.Item, error)
	Categories(ctx context.Context) ([]*merge.Item, error)
	CountOfKind(ctx context.Context, kind merge.Kind) (int, error)
	ItemsOfKind(ctx context.Context, kind merge.Kind) ([]*merge.Item, error)
	Apply(ctx context.Context, res *merge.Result, device string) (int64, int, error)
	AllItems(ctx context.Context) ([]*merge.Item, error)
	ItemsSince(ctx context.Context, seq int64) ([]*merge.Item, error)
	ItemsByKeys(ctx context.Context, keys map[merge.Kind][]string) ([]*merge.Item, error)
	ChildrenOf(ctx context.Context, mangaKeys []string) ([]*merge.Item, error)
	RenderCache(ctx context.Context) (*RenderCache, error)
	SetRenderCache(ctx context.Context, data []byte, etag string, seq int64) error
	MarkRendered(ctx context.Context, seq int64) error
	RawBlob(ctx context.Context) (*RawBlob, error)
	SetRawBlob(ctx context.Context, data []byte, etag string, seq int64, pending bool) error
	MarkRawCurrent(ctx context.Context, seq int64) error
	Clear(ctx context.Context) error
	SetDeviceCursor(ctx context.Context, dc DeviceCursor) error
}

type SyncStoreReader interface {
	Seq() int64
	Exists() bool
	RawBlob(ctx context.Context) (*RawBlob, error)
	RenderCache(ctx context.Context) (*RenderCache, error)
	GetItems(ctx context.Context, kind merge.Kind, keys []string) (map[string]*merge.Item, error)
	Categories(ctx context.Context) ([]*merge.Item, error)
	CountOfKind(ctx context.Context, kind merge.Kind) (int, error)
	ItemsOfKind(ctx context.Context, kind merge.Kind) ([]*merge.Item, error)
	AllItems(ctx context.Context) ([]*merge.Item, error)
	ItemsSince(ctx context.Context, seq int64) ([]*merge.Item, error)
	ItemsByKeys(ctx context.Context, keys map[merge.Kind][]string) ([]*merge.Item, error)
	ChildrenOf(ctx context.Context, mangaKeys []string) ([]*merge.Item, error)
}

type SyncStore interface {
	Tx(ctx context.Context, apiKey string, fn func(tx SyncStoreTx) error) error
	ReadTx(ctx context.Context, apiKey string, fn func(tx SyncStoreReader) error) error
}
