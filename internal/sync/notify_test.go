package sync

import (
	"context"
	"reflect"
	gosync "sync"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
)

type recordingNotifier struct {
	fakeNotifier
	mu       gosync.Mutex
	payloads []domain.NotificationPayload
}

func (n *recordingNotifier) Send(_ domain.NotificationEvent, payload domain.NotificationPayload) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.payloads = append(n.payloads, payload)
}

func (n *recordingNotifier) last(t *testing.T) domain.NotificationPayload {
	t.Helper()
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.payloads) == 0 {
		t.Fatal("no notification was sent")
	}
	return n.payloads[len(n.payloads)-1]
}

func newNotifyingService(t *testing.T) (*service, *recordingNotifier) {
	t.Helper()
	svc, _ := newTestService(t)
	notifier := &recordingNotifier{}
	svc.notificationService = notifier
	return svc, notifier
}

func TestReportSyncEvent_NotifiesWithWhatTheDeviceReports(t *testing.T) {
	svc, notifier := newNotifyingService(t)
	dev := domain.DeviceInfo{ID: "dev-1", Name: "Pixel 9", AppName: "TachiyomiSY", AppVersion: "1.12.0"}

	if err := svc.ReportSyncEvent(context.Background(), "key1", "SYNC_SUCCESS", dev, ""); err != nil {
		t.Fatal(err)
	}

	got := notifier.last(t)
	if got.Event != domain.NotificationEventSyncSuccess || got.Timestamp.IsZero() {
		t.Errorf("event = %q at %v, want SYNC_SUCCESS with a time", got.Event, got.Timestamp)
	}
	if want := (&domain.NotificationKey{Name: "t"}); !reflect.DeepEqual(got.Key, want) {
		t.Errorf("key = %+v, want %+v", got.Key, want)
	}
	if want := (&domain.NotificationDevice{ID: "dev-1", Name: "Pixel 9", AppName: "TachiyomiSY", AppVersion: "1.12.0"}); !reflect.DeepEqual(got.Device, want) {
		t.Errorf("device = %+v, want %+v", got.Device, want)
	}
	if got.Failure != nil || got.Title != "" || got.Summary != "" {
		t.Errorf("payload = %+v, want no failure and no text written for one service", got)
	}
}

func TestReportSyncEvent_NotifiesWithTheNameTheUserGaveTheDevice(t *testing.T) {
	svc, notifier := newNotifyingService(t)
	ctx := context.Background()
	if _, err := svc.Merge(ctx, MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: "dev-1", Name: "Pixel 9", AppName: "TachiyomiSY", AppVersion: "1.12.0"}, Full: true, Backup: &pb.Backup{},
	}); err != nil {
		t.Fatal(err)
	}
	devices, err := svc.ListDevices(ctx, "key1")
	if err != nil || len(devices) != 1 {
		t.Fatalf("ListDevices() = %+v, %v, want the one device", devices, err)
	}
	if _, err := svc.RenameDevice(ctx, "key1", devices[0].ID, "Kitchen tablet"); err != nil {
		t.Fatal(err)
	}

	if err := svc.ReportSyncEvent(ctx, "key1", "SYNC_FAILED", domain.DeviceInfo{ID: "dev-1", Name: "Pixel 9"}, "Failed to sync: 502 Bad Gateway"); err != nil {
		t.Fatal(err)
	}

	got := notifier.last(t)
	if want := (&domain.NotificationDevice{ID: "dev-1", Name: "Kitchen tablet", AppName: "TachiyomiSY", AppVersion: "1.12.0"}); !reflect.DeepEqual(got.Device, want) {
		t.Errorf("device = %+v, want %+v", got.Device, want)
	}
	if got.Protocol != ProtocolV2 {
		t.Errorf("protocol = %q, want %q", got.Protocol, ProtocolV2)
	}
	if want := (&domain.NotificationFailure{Detail: "Failed to sync: 502 Bad Gateway"}); !reflect.DeepEqual(got.Failure, want) {
		t.Errorf("failure = %+v, want %+v", got.Failure, want)
	}
}

func TestReportSyncEvent_LeavesOutWhatIsNotKnown(t *testing.T) {
	svc, notifier := newNotifyingService(t)

	if err := svc.ReportSyncEvent(context.Background(), "no-such-key", "SYNC_STARTED", domain.DeviceInfo{}, "still running"); err != nil {
		t.Fatal(err)
	}

	got := notifier.last(t)
	if got.Key != nil || got.Device != nil || got.Failure != nil || got.Protocol != "" {
		t.Errorf("payload = %+v, want no key, device, failure or protocol", got)
	}
}
