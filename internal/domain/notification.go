package domain

import (
	"context"
	"time"
)

type NotificationRepo interface {
	List(ctx context.Context) ([]Notification, error)
	Find(ctx context.Context, params NotificationQueryParams) ([]Notification, int, error)
	FindByID(ctx context.Context, id int) (*Notification, error)
	Store(ctx context.Context, notification Notification) (*Notification, error)
	Update(ctx context.Context, notification Notification) (*Notification, error)
	Delete(ctx context.Context, notificationID int) error
}

type NotificationSender interface {
	Send(ctx context.Context, payload NotificationPayload) error
	CanSend(event NotificationEvent) bool
}

type Notification struct {
	ID           int              `json:"id"`
	Name         string           `json:"name"`
	Type         NotificationType `json:"type"`
	Enabled      bool             `json:"enabled"`
	Events       []string         `json:"events"`
	Token        string           `json:"token"`
	APIKey       string           `json:"api_key"`
	Webhook      string           `json:"webhook"`
	Title        string           `json:"title"`
	Icon         string           `json:"icon"`
	Username     string           `json:"username"`
	Host         string           `json:"host"`
	Password     string           `json:"password"`
	Channel      string           `json:"channel"`
	Rooms        string           `json:"rooms"`
	Targets      string           `json:"targets"`
	Devices      string           `json:"devices"`
	QuietRoutine bool             `json:"quiet_routine"`
	CreatedAt    time.Time        `json:"created_at"`
	UpdatedAt    time.Time        `json:"updated_at"`
}

type NotificationPayload struct {
	Event      NotificationEvent
	Timestamp  time.Time
	Title      string
	Summary    string
	Key        *NotificationKey
	Device     *NotificationDevice
	Protocol   string
	Failure    *NotificationFailure
	Sync       *NotificationSync
	Update     *NotificationUpdate
	LoginBlock *NotificationLoginBlock
	Passkey    *NotificationPasskey
	Link       string
}

type NotificationKey struct {
	Name string `json:"name"`
}

type NotificationDevice struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name,omitempty"`
	AppName    string `json:"app_name,omitempty"`
	AppVersion string `json:"app_version,omitempty"`
}

type NotificationFailure struct {
	Cause  string `json:"cause,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type NotificationSync struct {
	Kind          SyncLogKind `json:"kind,omitempty"`
	DurationMS    int64       `json:"duration_ms"`
	UploadedItems int         `json:"uploaded_items"`
	SentItems     int         `json:"sent_items"`
	Changes       SyncChanges `json:"changes"`
}

type NotificationUpdate struct {
	CurrentVersion string `json:"current_version,omitempty"`
	NewVersion     string `json:"new_version"`
	ReleaseURL     string `json:"release_url,omitempty"`
}

type NotificationLoginBlock struct {
	Address  string
	Duration time.Duration
}

type NotificationPasskey struct {
	Name string `json:"name"`
}

type NotificationType string

const (
	NotificationTypeDiscord    NotificationType = "DISCORD"
	NotificationTypeNotifiarr  NotificationType = "NOTIFIARR"
	NotificationTypeIFTTT      NotificationType = "IFTTT"
	NotificationTypeJoin       NotificationType = "JOIN"
	NotificationTypeMattermost NotificationType = "MATTERMOST"
	NotificationTypeMatrix     NotificationType = "MATRIX"
	NotificationTypePushBullet NotificationType = "PUSH_BULLET"
	NotificationTypePushover   NotificationType = "PUSHOVER"
	NotificationTypeRocketChat NotificationType = "ROCKETCHAT"
	NotificationTypeSlack      NotificationType = "SLACK"
	NotificationTypeTelegram   NotificationType = "TELEGRAM"
	NotificationTypeNtfy       NotificationType = "NTFY"
	NotificationTypeWebhook    NotificationType = "WEBHOOK"
)

type NotificationEvent string

const (
	NotificationEventAppUpdateAvailable NotificationEvent = "SERVER_UPDATE_AVAILABLE"
	NotificationEventSyncStarted        NotificationEvent = "SYNC_STARTED"
	NotificationEventSyncSuccess        NotificationEvent = "SYNC_SUCCESS"
	NotificationEventSyncFailed         NotificationEvent = "SYNC_FAILED"
	NotificationEventSyncError          NotificationEvent = "SYNC_ERROR"
	NotificationEventSyncCancelled      NotificationEvent = "SYNC_CANCELLED"
	NotificationEventPasswordChanged    NotificationEvent = "PASSWORD_CHANGED"
	NotificationEventLoginBlocked       NotificationEvent = "LOGIN_BLOCKED"
	NotificationEventPasskeyAdded       NotificationEvent = "PASSKEY_ADDED"
	NotificationEventTest               NotificationEvent = "TEST"
)

type NotificationEventArr []NotificationEvent

type NotificationQueryParams struct {
	Limit   uint64
	Offset  uint64
	Sort    map[string]string
	Filters struct {
		Indexers   []string
		PushStatus string
	}
	Search string
}
