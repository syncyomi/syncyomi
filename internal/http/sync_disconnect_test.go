package http

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/database"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/internal/notification"
	"github.com/SyncYomi/SyncYomi/internal/sync"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
)

type silentNotifier struct{ notification.Service }

type cancelOnEOF struct {
	io.Reader
	cancel context.CancelFunc
}

func (c cancelOnEOF) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	if err == io.EOF {
		c.cancel()
	}
	return n, err
}

func newRealSyncRouter(t *testing.T) (*chi.Mux, sync.Service) {
	t.Helper()
	log := logger.Mock()
	db, err := database.NewDB(&domain.Config{DatabaseType: "sqlite", ConfigPath: t.TempDir()}, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Open(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	apiRepo := database.NewAPIRepo(log, db)
	if err := apiRepo.Store(context.Background(), &domain.APIKey{Name: "t", Key: "key1", Scopes: []string{}}); err != nil {
		t.Fatal(err)
	}
	svc := sync.NewService(log, database.NewSyncRepo(log, db, 3), database.NewSyncStore(log, db, 3), silentNotifier{}, apiRepo)
	t.Cleanup(svc.Flush)

	r := chi.NewRouter()
	r.Route("/", func(r chi.Router) {
		newSyncHandler(encoder{}, zerolog.Nop(), svc, 0).Routes(r)
	})
	return r, svc
}

func disconnectingRequest(t *testing.T, method, target string, body []byte) *http.Request {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req := httptest.NewRequestWithContext(ctx, method, target, cancelOnEOF{Reader: bytes.NewReader(body), cancel: cancel})
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "phone")
	return req
}

func mangaUrls(t *testing.T, data []byte) []string {
	t.Helper()
	b, err := backup.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range b.BackupManga {
		out = append(out, m.Url)
	}
	return out
}

func TestMerge_CommitsAfterTheClientDisconnects(t *testing.T) {
	router, svc := newRealSyncRouter(t)
	req := disconnectingRequest(t, http.MethodPost, "/v2/merge", encodedBackup(t, "/m"))
	req.Header.Set("X-Sync-Full", "true")

	router.ServeHTTP(httptest.NewRecorder(), req)

	snap, err := svc.Snapshot(context.Background(), "key1", 0)
	if err != nil {
		t.Fatalf("snapshot after the disconnected merge: %v", err)
	}
	if got := mangaUrls(t, snap.Data); len(got) != 1 || got[0] != "/m" {
		t.Errorf("stored manga = %v, want [/m]", got)
	}
}

func TestDeletions_CommitAfterTheClientDisconnects(t *testing.T) {
	router, svc := newRealSyncRouter(t)
	if _, err := svc.Merge(context.Background(), sync.MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: "other"}, Full: true, Backup: mustDecode(t, encodedBackup(t, "/m")),
	}); err != nil {
		t.Fatal(err)
	}
	req := disconnectingRequest(t, http.MethodPost, "/v2/deletions", []byte(`{"items":[{"kind":"manga","key":"1|/m"}]}`))

	router.ServeHTTP(httptest.NewRecorder(), req)

	snap, err := svc.Snapshot(context.Background(), "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := mangaUrls(t, snap.Data); len(got) != 0 {
		t.Errorf("manga after the disconnected deletion = %v, want none", got)
	}
}

func TestPutContent_StoresAfterTheClientDisconnects(t *testing.T) {
	router, svc := newRealSyncRouter(t)
	blob := encodedBackup(t, "/m")
	req := disconnectingRequest(t, http.MethodPut, "/content", blob)

	router.ServeHTTP(httptest.NewRecorder(), req)

	snap, err := svc.GetContent(context.Background(), "key1")
	if err != nil {
		t.Fatalf("get after the disconnected put: %v", err)
	}
	if !bytes.Equal(snap.Data, blob) {
		t.Errorf("stored content differs from the uploaded blob")
	}
}

func mustDecode(t *testing.T, data []byte) *pb.Backup {
	t.Helper()
	b, err := backup.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
