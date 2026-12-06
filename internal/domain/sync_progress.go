package domain

import "time"

type SyncStage string

const (
	SyncStageWaiting   SyncStage = "waiting"
	SyncStageReceiving SyncStage = "receiving"
	SyncStageMerging   SyncStage = "merging"
	SyncStageSending   SyncStage = "sending"
)

type SyncProgressParts struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

type SyncProgressBytes struct {
	Received int64 `json:"received"`
	Expected int64 `json:"expected"`
}

type SyncProgress struct {
	DeviceID       string             `json:"device_id"`
	DeviceName     string             `json:"device_name"`
	Kind           SyncLogKind        `json:"kind"`
	Stage          SyncStage          `json:"stage"`
	Parts          *SyncProgressParts `json:"parts"`
	Bytes          SyncProgressBytes  `json:"bytes"`
	BytesReceived  int64              `json:"bytes_received"`
	UploadedItems  int                `json:"uploaded_items"`
	SentItems      int                `json:"sent_items"`
	StartedAt      time.Time          `json:"started_at"`
	LastActivityAt time.Time          `json:"last_activity_at"`
}
