package sync

import (
	"context"
	"slices"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

func (s *service) syncNotification(ctx context.Context, apiKey string, event domain.NotificationEvent, dev domain.DeviceInfo, detailMessage string, at time.Time) domain.NotificationPayload {
	payload := domain.NotificationPayload{Event: event, Timestamp: at}

	if key, err := s.apiRepo.Get(ctx, apiKey); err == nil && key != nil && key.Name != "" {
		payload.Key = &domain.NotificationKey{Name: key.Name}
	}

	device := domain.NotificationDevice{ID: dev.ID, Name: dev.Name, AppName: dev.AppName, AppVersion: dev.AppVersion}
	if stored := s.storedDevice(ctx, apiKey, dev.Key()); stored != nil {
		payload.Protocol = stored.Protocol
		if stored.DisplayName != "" {
			device.Name = stored.DisplayName
		}
		if device.AppName == "" {
			device.AppName, device.AppVersion = stored.AppName, stored.AppVersion
		}
	}
	if device != (domain.NotificationDevice{}) {
		payload.Device = &device
	}

	if detailMessage != "" && endedWithoutSyncing(event) {
		payload.Failure = &domain.NotificationFailure{Detail: detailMessage}
	}

	return payload
}

func notifiedSync(closed closedSync) *domain.NotificationSync {
	if !closed.sawRequest {
		return nil
	}

	sync := &domain.NotificationSync{
		DurationMS:    closed.entry.DurationMS,
		UploadedItems: closed.entry.UploadedItems,
		SentItems:     closed.entry.SentItems,
		Changes:       closed.entry.Changes,
	}
	if closed.hasMerged {
		sync.Kind = closed.entry.Kind
	}

	return sync
}

func endedWithoutSyncing(event domain.NotificationEvent) bool {
	switch event {
	case domain.NotificationEventSyncFailed, domain.NotificationEventSyncError, domain.NotificationEventSyncCancelled:
		return true
	}

	return false
}

func (s *service) storedDevice(ctx context.Context, apiKey string, deviceKey string) *domain.SyncDevice {
	if deviceKey == "" {
		return nil
	}

	devices, err := s.repo.ListDevices(ctx, apiKey)
	if err != nil {
		s.log.Debug().Err(err).Msg("could not look up the device for a notification")
		return nil
	}

	i := slices.IndexFunc(devices, func(d domain.SyncDevice) bool { return d.DeviceID == deviceKey })
	if i < 0 {
		return nil
	}

	return &devices[i]
}
