package sync

import (
	"context"
	"testing"
)

func TestWriteMerge_ReleasesTheStoredItemViewAfterTheWrite(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true)))
	ctx := context.Background()
	b := library(nil, mangaOf(1, "/a", 2, true))
	items, err := splitBackup(b)
	if err != nil {
		t.Fatal(err)
	}
	req := MergeRequest{APIKey: "key1", Device: device("A"), Backup: b}
	prepared, err := svc.prepareMerge(ctx, req, items)
	if err != nil || prepared.view == nil {
		t.Fatalf("prepareMerge() = %+v, %v, want a view of the stored items", prepared, err)
	}

	if _, _, _, err := svc.writeMerge(ctx, req, prepared); err != nil {
		t.Fatalf("writeMerge() error = %v", err)
	}

	if prepared.view != nil {
		t.Error("the prepared merge still holds its view of the stored items after the write")
	}
}
