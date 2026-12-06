package sync

import (
	"context"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
)

func TestDevice_AppFieldsAreRecordedOnV1AndV2Writes(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})

	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{ID: "old", Name: "Old phone", AppName: "TachiyomiSY", AppVersion: "1.12.0"}, "", blob); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Merge(ctx, MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: "new", Name: "New phone", AppName: "Mihon", AppVersion: "0.19.0"}, Full: true, Backup: &pb.Backup{},
	}); err != nil {
		t.Fatal(err)
	}

	devices, err := svc.ListDevices(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]string{}
	for _, d := range devices {
		got[d.DeviceID] = [2]string{d.AppName, d.AppVersion}
	}
	if got["old"] != [2]string{"TachiyomiSY", "1.12.0"} || got["new"] != [2]string{"Mihon", "0.19.0"} {
		t.Errorf("app fields = %v, want TachiyomiSY 1.12.0 for the v1 device and Mihon 0.19.0 for the v2 device", got)
	}
}
