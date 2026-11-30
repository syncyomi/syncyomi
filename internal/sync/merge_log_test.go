package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	gosync "sync"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

type logCapture struct {
	mu  gosync.Mutex
	buf bytes.Buffer
}

func (c *logCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.Write(p)
}

func (c *logCapture) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.buf.Reset()
}

func (c *logCapture) raw() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}

func (c *logCapture) entries(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(c.raw()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		out = append(out, entry)
	}
	return out
}

func captureLogs(svc *service) *logCapture {
	capture := &logCapture{}
	svc.log = zerolog.New(capture)
	return capture
}

var mergePhaseDurations = []string{"lock_wait", "settle", "prepare", "write", "respond", "total"}

func TestMerge_LogsOneInfoLinePerSuccessfulMerge(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/secret-title", 1, true, chapterOf("/c1", 1, false)),
	}})
	logs := captureLogs(svc)

	resp := sync2(t, svc, "A", seed.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/secret-title", 2, true, chapterOf("/c1", 2, true)),
	}})

	entries := logs.entries(t)
	if len(entries) != 1 {
		t.Fatalf("log entries = %d, want exactly one: %s", len(entries), logs.raw())
	}
	entry := entries[0]
	if entry["level"] != "info" || entry["message"] != "merged" {
		t.Errorf("entry = %v/%v, want info/merged", entry["level"], entry["message"])
	}
	wantNumbers := map[string]float64{
		"cursor":         float64(seed.Cursor),
		"seq":            float64(resp.Cursor),
		"uploaded_items": 2,
		"written":        2,
		"tombstones":     0,
		"returned_manga": float64(len(resp.Backup.BackupManga)),
	}
	for field, want := range wantNumbers {
		if got, ok := entry[field].(float64); !ok || got != want {
			t.Errorf("%s = %v, want %v", field, entry[field], want)
		}
	}
	if entry["device"] != "A" || entry["full"] != false {
		t.Errorf("device = %v, full = %v, want A and false", entry["device"], entry["full"])
	}
	for _, field := range mergePhaseDurations {
		if got, ok := entry[field].(float64); !ok || got < 0 {
			t.Errorf("%s = %v, want a non-negative duration", field, entry[field])
		}
	}
}

func TestMerge_LogLineCarriesNoKeyTitleOrUrl(t *testing.T) {
	svc, _ := newTestService(t)
	logs := captureLogs(svc)

	sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/secret-title", 1, true, chapterOf("/secret-chapter", 1, false)),
	}})

	for _, secret := range []string{"key1", "secret-title", "secret-chapter"} {
		if strings.Contains(logs.raw(), secret) {
			t.Errorf("log line contains %q: %s", secret, logs.raw())
		}
	}
}

func TestMerge_LogsOneErrorLineWithTheMeasuredPhasesWhenTheMergeFails(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false))}})
	failReadsAfterAWrite(recordStore(svc))
	logs := captureLogs(svc)

	_, err := svc.Merge(context.Background(), MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: "A"}, Cursor: seed.Cursor,
		Backup: &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 2, true, chapterOf("/c1", 2, true))}},
	})

	if err == nil {
		t.Fatal("merge succeeded, want the failed response read")
	}
	entries := logs.entries(t)
	if len(entries) != 1 {
		t.Fatalf("log entries = %d, want exactly one: %s", len(entries), logs.raw())
	}
	entry := entries[0]
	if entry["level"] != "error" || entry["message"] != "merge failed" || entry["error"] != "read failed" {
		t.Errorf("entry = %v, want an error-level merge failed carrying the cause", entry)
	}
	if got, ok := entry["written"].(float64); !ok || got != 2 {
		t.Errorf("written = %v, want the 2 writes committed before the response read failed", entry["written"])
	}
	for _, field := range []string{"seq", "returned_manga"} {
		if _, present := entry[field]; present {
			t.Errorf("%s = %v on a merge that produced no response", field, entry[field])
		}
	}
	for _, field := range mergePhaseDurations {
		if _, ok := entry[field].(float64); !ok {
			t.Errorf("%s = %v, want the measured duration", field, entry[field])
		}
	}
}

func TestMerge_LogsAPanickingMergeAsFailedAndLetsThePanicThrough(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	recordStore(svc).afterRead = func([]string) { panic("store exploded") }
	logs := captureLogs(svc)

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: domain.DeviceInfo{ID: "A"}, Cursor: seed.Cursor, Backup: &pb.Backup{}})
	}()

	if recovered != "store exploded" {
		t.Errorf("recovered = %v, want the original panic value", recovered)
	}
	entries := logs.entries(t)
	if len(entries) != 1 {
		t.Fatalf("log entries = %d, want exactly one: %s", len(entries), logs.raw())
	}
	entry := entries[0]
	if entry["level"] != "error" || entry["message"] != "merge failed" {
		t.Errorf("entry = %v/%v, want error/merge failed", entry["level"], entry["message"])
	}
	if msg, _ := entry["error"].(string); !strings.Contains(msg, "store exploded") {
		t.Errorf("error = %v, want it to describe the panic", entry["error"])
	}
}

func TestMerge_LogsAMalformedUploadAtWarn(t *testing.T) {
	svc, _ := newTestService(t)
	logs := captureLogs(svc)
	malformed := mangaOf(1, "/m", 1, true)
	malformed.Title = "\xff"

	_, err := svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: domain.DeviceInfo{ID: "A"}, Backup: &pb.Backup{BackupManga: []*pb.BackupManga{malformed}}})

	if !errors.Is(err, ErrBadPayload) {
		t.Fatalf("merge err = %v, want ErrBadPayload", err)
	}
	entries := logs.entries(t)
	if len(entries) != 1 || entries[0]["level"] != "warn" || entries[0]["message"] != "merge failed" {
		t.Errorf("entries = %v, want one warn merge failed", entries)
	}
}

func TestMerge_LogsAClientThatLeftWhileQueuedAtDebug(t *testing.T) {
	svc, _ := newTestService(t)
	release, err := svc.locks.lock(context.Background(), "key1")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	logs := captureLogs(svc)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = svc.Merge(ctx, MergeRequest{APIKey: "key1", Device: domain.DeviceInfo{ID: "A"}, Full: true, Backup: &pb.Backup{}})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("merge err = %v, want context.Canceled", err)
	}
	entries := logs.entries(t)
	if len(entries) != 1 || entries[0]["level"] != "debug" || entries[0]["message"] != "merge failed" {
		t.Fatalf("entries = %v, want one debug merge failed", entries)
	}
	for _, field := range []string{"settle", "prepare", "write", "respond"} {
		if got, ok := entries[0][field].(float64); !ok || got != 0 {
			t.Errorf("%s = %v, want 0 for a phase that never ran", field, entries[0][field])
		}
	}
}
