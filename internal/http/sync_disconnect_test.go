package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	gosync "sync"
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

type cancelingStore struct {
	domain.SyncStore
	mu     gosync.Mutex
	cancel context.CancelFunc
}

func (c *cancelingStore) armWith(cancel context.CancelFunc) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cancel = cancel
}

func (c *cancelingStore) fire() {
	c.mu.Lock()
	cancel := c.cancel
	c.cancel = nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (c *cancelingStore) Tx(ctx context.Context, apiKey string, fn func(tx domain.SyncStoreTx) error) error {
	c.fire()
	return c.SyncStore.Tx(ctx, apiKey, fn)
}

func (c *cancelingStore) ReadTx(ctx context.Context, apiKey string, fn func(tx domain.SyncStoreReader) error) error {
	c.fire()
	return c.SyncStore.ReadTx(ctx, apiKey, fn)
}

func newRealSyncRouter(t testing.TB) (*chi.Mux, sync.Service, *cancelingStore) {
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
	store := &cancelingStore{SyncStore: database.NewSyncStore(log, db, 3)}
	svc := sync.NewService(log, database.NewSyncRepo(log, db, 3), store, silentNotifier{}, apiRepo, backup.NoLimit)
	t.Cleanup(svc.Flush)

	r := chi.NewRouter()
	r.Route("/", func(r chi.Router) {
		newSyncHandler(encoder{}, zerolog.Nop(), svc, 0, 0).Routes(r)
	})
	return r, svc, store
}

func disconnectingRequest(t *testing.T, store *cancelingStore, method, target string, body []byte) *http.Request {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	store.armWith(cancel)
	req := httptest.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "phone")
	return req
}

func mangaUrls(t *testing.T, data []byte) []string {
	t.Helper()
	b, err := backup.Decode(data, backup.NoLimit)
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
	router, svc, store := newRealSyncRouter(t)
	req := disconnectingRequest(t, store, http.MethodPost, "/v2/merge", encodedBackup(t, "/m"))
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
	router, svc, store := newRealSyncRouter(t)
	if _, err := svc.Merge(context.Background(), sync.MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: "other"}, Full: true, Backup: mustDecode(t, encodedBackup(t, "/m")),
	}); err != nil {
		t.Fatal(err)
	}
	req := disconnectingRequest(t, store, http.MethodPost, "/v2/deletions", []byte(`{"items":[{"kind":"manga","key":"1|/m"}]}`))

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
	router, svc, store := newRealSyncRouter(t)
	blob := encodedBackup(t, "/m")
	req := disconnectingRequest(t, store, http.MethodPut, "/content", blob)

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
	b, err := backup.Decode(data, backup.NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSyncWrites_DoNotLogAnErrorWhenTheClientLeftWhileQueued(t *testing.T) {
	tests := []struct {
		name      string
		mock      *mockSyncService
		method    string
		target    string
		body      []byte
		headers   map[string]string
		wantNoLog bool
	}{
		{name: "merge", wantNoLog: true, mock: &mockSyncService{mergeErr: context.Canceled}, method: http.MethodPost, target: "/v2/merge", body: encodedBackup(t, "/m"), headers: map[string]string{"X-Device-ID": "d"}},
		{name: "deletions", mock: &mockSyncService{deleteErr: context.Canceled}, method: http.MethodPost, target: "/v2/deletions", body: []byte(`{"items":[{"kind":"manga","key":"1|/m"}]}`), headers: map[string]string{"X-Device-ID": "d"}},
		{name: "put", mock: &mockSyncService{putErr: context.Canceled}, method: http.MethodPut, target: "/content", body: encodedBackup(t, "/m")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			r := chi.NewRouter()
			r.Route("/", func(r chi.Router) {
				newSyncHandler(encoder{}, zerolog.New(&logs).Level(zerolog.DebugLevel), tt.mock, 0, 0).Routes(r)
			})
			req := httptest.NewRequest(tt.method, tt.target, bytes.NewReader(tt.body))
			req.Header.Set("X-API-Token", "key1")
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()

			r.ServeHTTP(rec, req)

			if strings.Contains(logs.String(), `"level":"error"`) {
				t.Errorf("an abandoned request was logged as an error: %s", logs.String())
			}
			if tt.wantNoLog && logs.Len() > 0 {
				t.Errorf("handler logged %s, want nothing: the service already logs the merge", logs.String())
			}
			if rec.Code == http.StatusInternalServerError {
				t.Errorf("status = %d, want no answer for a client that left", rec.Code)
			}
		})
	}
}
