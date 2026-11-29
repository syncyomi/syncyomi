package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/database"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"github.com/SyncYomi/SyncYomi/internal/sync"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
)

func TestDetachedWriteContext(t *testing.T) {
	type ctxKey struct{}
	parent, cancel := context.WithCancel(context.WithValue(context.Background(), ctxKey{}, "key1"))
	cancel()

	ctx, done := detachedWriteContext(parent)

	if err := ctx.Err(); err != nil {
		t.Fatalf("detached context err = %v, want nil", err)
	}
	if got := ctx.Value(ctxKey{}); got != "key1" {
		t.Errorf("detached context value = %v, want key1", got)
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("detached context has no deadline")
	}
	if left := time.Until(deadline); left <= 0 || left > requestTimeout {
		t.Errorf("deadline in %v, want within (0, %v]", left, requestTimeout)
	}

	// a no-op cancel func would pass every assertion above and leak a requestTimeout timer
	// per request, so the release must be observed.
	done()
	if err := ctx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("context err after done() = %v, want context.Canceled (cancel func released nothing)", err)
	}
}

// cancelAfterBody delivers the body and then cancels the request: what a client that gives
// up while the server is still working looks like to the handler.
type cancelAfterBody struct {
	r      io.Reader
	cancel context.CancelFunc
	done   bool
}

func (c *cancelAfterBody) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err == io.EOF && !c.done {
		c.done = true
		c.cancel()
	}
	return n, err
}

// cancellingStore cancels the client request immediately before the service opens a write
// transaction, that is just before BeginTx: the cancellation lands after the handler
// detached, which is the window a request context cannot survive. txCalls counts the Tx
// entries so a test can prove this wrapper was reached at all instead of silently
// degrading into a plain happy-path merge.
type cancellingStore struct {
	domain.SyncStore
	cancel  context.CancelFunc
	txCalls *int
}

func (c cancellingStore) Tx(ctx context.Context, key string, fn func(domain.SyncStoreTx) error) error {
	(*c.txCalls)++
	c.cancel()
	return c.SyncStore.Tx(ctx, key, fn)
}

// newStoreSyncService wires the real sync service over a real sqlite store, so a test can
// see whether the write actually committed rather than what a mock was told.
func newStoreSyncService(t *testing.T) (sync.Service, domain.SyncStore) {
	t.Helper()
	return newStoreSyncServiceWrap(t, nil)
}

// newStoreSyncServiceWrap is newStoreSyncService with a wrapper in front of the store, so a
// test can act at the exact moment the service opens its transaction.
func newStoreSyncServiceWrap(t *testing.T, wrap func(domain.SyncStore) domain.SyncStore) (sync.Service, domain.SyncStore) {
	t.Helper()
	cfg := &domain.Config{DatabaseType: "sqlite", ConfigPath: t.TempDir()}
	log := logger.New(cfg)
	db, err := database.NewDB(cfg, log)
	if err != nil {
		t.Fatalf("new db: %v", err)
	}
	if err := db.Open(); err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	store := database.NewSyncStore(log, db, 3)
	var serviceStore domain.SyncStore = store
	if wrap != nil {
		serviceStore = wrap(store)
	}
	// the repo and the notification service are not on the merge path, but the handler's
	// RecordContentAccess bookkeeping runs the repo in the background
	svc := sync.NewService(log, stubSyncRepo{}, serviceStore, nil, nil)
	t.Cleanup(svc.Flush)
	return svc, store
}

// stubSyncRepo is a no-op domain.SyncRepo.
type stubSyncRepo struct{}

func (stubSyncRepo) GetSyncDataETag(context.Context, string) (*string, error) { return nil, nil }
func (stubSyncRepo) GetSyncDataAndETag(context.Context, string) ([]byte, *string, error) {
	return nil, nil, nil
}
func (stubSyncRepo) SetSyncData(context.Context, string, []byte) (*string, error) { return nil, nil }
func (stubSyncRepo) SetSyncDataIfMatch(context.Context, string, string, []byte) (*string, error) {
	return nil, nil
}
func (stubSyncRepo) ListHistory(context.Context, string) ([]domain.SyncHistoryEntry, error) {
	return nil, nil
}
func (stubSyncRepo) GetHistoryData(context.Context, string, int) ([]byte, error) { return nil, nil }
func (stubSyncRepo) TouchDevice(context.Context, string, domain.DeviceInfo, string, string, string, string) error {
	return nil
}
func (stubSyncRepo) ListDevices(context.Context, string) ([]domain.SyncDevice, error) {
	return nil, nil
}
func (stubSyncRepo) DeleteDevice(context.Context, string, int, string) error { return nil }
func (stubSyncRepo) UpsertStatus(context.Context, string, domain.SyncStatus) error {
	return nil
}
func (stubSyncRepo) GetStatus(context.Context, string) (*domain.SyncStatus, error) { return nil, nil }

func newRouterForService(svc sync.Service) *chi.Mux {
	r := chi.NewRouter()
	r.Route("/", func(r chi.Router) {
		newSyncHandler(encoder{}, zerolog.Nop(), svc, 0).Routes(r)
	})
	return r
}

// newMockRouterForService mounts the client and the admin routes of one mock service, so a
// test can see the context each handler hands the service.
func newMockRouterForService(mock *mockSyncService) *chi.Mux {
	r := chi.NewRouter()
	r.Route("/", func(r chi.Router) {
		h := newSyncHandler(encoder{}, zerolog.Nop(), mock, 0)
		h.Routes(r)
		h.AdminRoutes(r)
	})
	return r
}

// readManga reads the stored manga row and the store seq back, which only moves when the
// transaction committed.
func readManga(t *testing.T, store domain.SyncStore, key string) (int64, *merge.Item) {
	t.Helper()
	ctx := context.Background()
	var (
		seq  int64
		item *merge.Item
	)
	if err := store.ReadTx(ctx, "key1", func(tx domain.SyncStoreReader) error {
		seq = tx.Seq()
		got, err := tx.GetItems(ctx, merge.KindManga, []string{key})
		if err != nil {
			return err
		}
		item = got[key]
		return nil
	}); err != nil {
		t.Fatalf("read store: %v", err)
	}
	return seq, item
}

func TestSyncV2_mergeSurvivesClientDisconnect(t *testing.T) {
	tests := []struct {
		name string
		// build returns the request and, when the case cancels from the body, the reader
		// whose EOF must be observed.
		build func(t *testing.T, body []byte, ctx context.Context, cancel context.CancelFunc) (*http.Request, *cancelAfterBody)
		// wrap installs a store wrapper between the service and the real store; txCalls
		// is shared with the wrapper so the test can assert the wrapper was reached.
		wrap func(cancel context.CancelFunc, txCalls *int) func(domain.SyncStore) domain.SyncStore
	}{
		{
			name: "cancelled before the handler runs",
			build: func(t *testing.T, body []byte, ctx context.Context, cancel context.CancelFunc) (*http.Request, *cancelAfterBody) {
				t.Helper()
				cancel()
				return httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(body)).WithContext(ctx), nil
			},
		},
		{
			name: "cancelled while the body is read",
			build: func(t *testing.T, body []byte, ctx context.Context, cancel context.CancelFunc) (*http.Request, *cancelAfterBody) {
				t.Helper()
				reader := &cancelAfterBody{r: bytes.NewReader(body), cancel: cancel}
				return httptest.NewRequest(http.MethodPost, "/v2/merge", reader).WithContext(ctx), reader
			},
		},
		{
			name: "cancelled just before the write transaction",
			build: func(t *testing.T, body []byte, ctx context.Context, _ context.CancelFunc) (*http.Request, *cancelAfterBody) {
				t.Helper()
				return httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(body)).WithContext(ctx), nil
			},
			wrap: func(cancel context.CancelFunc, txCalls *int) func(domain.SyncStore) domain.SyncStore {
				return func(store domain.SyncStore) domain.SyncStore {
					return cancellingStore{SyncStore: store, cancel: cancel, txCalls: txCalls}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			req, reader := tt.build(t, encodedBackup(t, "/m"), ctx, cancel)
			var (
				wrap    func(domain.SyncStore) domain.SyncStore
				txCalls int
			)
			if tt.wrap != nil {
				wrap = tt.wrap(cancel, &txCalls)
			}
			svc, store := newStoreSyncServiceWrap(t, wrap)
			req.Header.Set("X-API-Token", "key1")
			req.Header.Set("X-Device-ID", "phone")
			rec := httptest.NewRecorder()
			newRouterForService(svc).ServeHTTP(rec, req)

			// without this the body case degrades into a copy of the pre-cancelled case as
			// soon as the body reader is wrapped again, and still passes.
			if reader != nil && !reader.done {
				t.Fatal("body reader never reached EOF, cancellation did not fire")
			}

			// without this the wrapper can be dropped (wrap == nil) and the case degrades
			// into a copy of the pre-cancelled case, still passing.
			if tt.wrap != nil && txCalls == 0 {
				t.Fatalf("cancelling store Tx called %d times, want >=1: the wrapper was never reached, so this case does not prove the merge survives a cancel just before BeginTx", txCalls)
			}

			// not Fatal: the store assertions below are what names the missing state.
			if rec.Code != http.StatusOK {
				t.Errorf("status = %d, want %d (%s)", rec.Code, http.StatusOK, rec.Body.String())
			}
			if got := rec.Header().Get("X-Sync-Cursor"); got != "1" {
				t.Errorf("cursor header = %q, want 1", got)
			}

			seq, item := readManga(t, store, "1|/m")
			if seq != 1 {
				t.Errorf("store seq = %d, want 1", seq)
			}
			if item == nil || item.Deleted || item.Seq != 1 || item.OriginDevice != "phone" {
				t.Errorf("stored manga = %+v, want seq 1 written by phone", item)
			}
		})
	}
}

func TestSyncV2_deletionsSurvivesClientDisconnect(t *testing.T) {
	svc, store := newStoreSyncService(t)
	b, err := backup.Decode(encodedBackup(t, "/m"))
	if err != nil {
		t.Fatalf("decode backup: %v", err)
	}
	if _, err := svc.Merge(context.Background(), sync.MergeRequest{
		APIKey: "key1",
		Device: domain.DeviceInfo{ID: "seed"},
		Backup: b,
	}); err != nil {
		t.Fatalf("seed merge: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/v2/deletions",
		bytes.NewReader([]byte(`{"items":[{"kind":"manga","key":"1|/m"}]}`))).WithContext(ctx)
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "phone")
	rec := httptest.NewRecorder()
	newRouterForService(svc).ServeHTTP(rec, req)

	// not Fatal: the store assertions below are what names the missing state.
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d (%s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if body := rec.Body.String(); body != `{"acknowledged":1,"applied":1}`+"\n" {
		t.Errorf("body = %q, want one applied deletion", body)
	}

	seq, item := readManga(t, store, "1|/m")
	if seq != 2 {
		t.Errorf("store seq = %d, want 2", seq)
	}
	if item == nil || !item.Deleted || item.Seq != 2 {
		t.Errorf("stored manga = %+v, want tombstoned at seq 2", item)
	}
}

// TestSyncV2_detachedWriteContextScope pins which handlers detach from the request and
// which must not: a careless edit that applies detachedWriteContext to a read path would
// silently break client cancellation there.
func TestSyncV2_detachedWriteContextScope(t *testing.T) {
	cancelledCtx := func(t *testing.T) context.Context {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		cancel()
		return ctx
	}

	// a read must see the client's cancellation, so it keeps the request context
	assertNotDetached := func(t *testing.T, method string, got ctxSnapshot) {
		t.Helper()
		if !got.called {
			t.Fatalf("%s did not reach the service", method)
		}
		if !errors.Is(got.err, context.Canceled) {
			t.Errorf("%s context err = %v, want context.Canceled: a read path must keep honouring the request", method, got.err)
		}
	}

	// a write must outlive the client, so it gets a context that is not cancelled and is
	// bounded by requestTimeout
	assertDetached := func(t *testing.T, method string, got ctxSnapshot) {
		t.Helper()
		if !got.called {
			t.Fatalf("%s did not reach the service", method)
		}
		if got.err != nil {
			t.Errorf("%s context err = %v, want nil: the write must outlive the request", method, got.err)
		}
		if !got.deadline {
			t.Errorf("%s context has no deadline, want one bounded by requestTimeout", method)
		}
	}

	serve := func(t *testing.T, mock *mockSyncService, req *http.Request) {
		t.Helper()
		newMockRouterForService(mock).ServeHTTP(httptest.NewRecorder(), req)
	}

	t.Run("snapshot is not detached", func(t *testing.T) {
		mock := &mockSyncService{snapshot: &sync.Snapshot{Data: []byte("x"), ETag: "seq=1", Cursor: 1}}
		req := httptest.NewRequest(http.MethodGet, "/v2/snapshot", nil).WithContext(cancelledCtx(t))
		req.Header.Set("X-API-Token", "key1")
		serve(t, mock, req)
		assertNotDetached(t, "Snapshot", mock.snapshotCtx)
	})

	t.Run("getContent is not detached", func(t *testing.T) {
		mock := &mockSyncService{snapshot: &sync.Snapshot{Data: []byte("x"), ETag: "seq=1"}}
		req := httptest.NewRequest(http.MethodGet, "/content", nil).WithContext(cancelledCtx(t))
		req.Header.Set("X-API-Token", "key1")
		serve(t, mock, req)
		assertNotDetached(t, "GetContent", mock.getContentCtx)
	})

	t.Run("merge is detached", func(t *testing.T) {
		mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
		req := httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(encodedBackup(t, "/m"))).WithContext(cancelledCtx(t))
		req.Header.Set("X-API-Token", "key1")
		req.Header.Set("X-Device-ID", "phone")
		serve(t, mock, req)
		assertDetached(t, "Merge", mock.mergeCtx)
	})

	t.Run("deletions is detached", func(t *testing.T) {
		mock := &mockSyncService{deleteApplied: 1}
		req := httptest.NewRequest(http.MethodPost, "/v2/deletions",
			bytes.NewReader([]byte(`{"items":[{"kind":"manga","key":"1|/m"}]}`))).WithContext(cancelledCtx(t))
		req.Header.Set("X-API-Token", "key1")
		req.Header.Set("X-Device-ID", "phone")
		serve(t, mock, req)
		assertDetached(t, "DeleteItems", mock.deleteItemsCtx)
	})

	t.Run("putContent is detached", func(t *testing.T) {
		mock := &mockSyncService{putEtag: "uuid=1"}
		req := httptest.NewRequest(http.MethodPut, "/content", bytes.NewReader([]byte("payload"))).WithContext(cancelledCtx(t))
		req.Header.Set("X-API-Token", "key1")
		req.Header.Set("X-Device-ID", "phone")
		serve(t, mock, req)
		assertDetached(t, "PutContent", mock.putCtx)
	})

	t.Run("deleteDevice is detached", func(t *testing.T) {
		mock := &mockSyncService{}
		req := httptest.NewRequest(http.MethodDelete, "/key1/devices/3?device_id=phone", nil).WithContext(cancelledCtx(t))
		serve(t, mock, req)
		assertDetached(t, "DeleteDevice", mock.deleteDeviceCtx)
	})

	t.Run("restoreHistory is detached", func(t *testing.T) {
		mock := &mockSyncService{restoreEtag: strPtr("seq=9")}
		req := httptest.NewRequest(http.MethodPost, "/key1/history/1/restore", nil).WithContext(cancelledCtx(t))
		req.Header.Set("If-Match", "seq=8")
		serve(t, mock, req)
		assertDetached(t, "RestoreHistory", mock.restoreCtx)
	})
}
