package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"testing/iotest"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/sync"
)

type steppingClock struct{ now time.Time }

func (c *steppingClock) Now() time.Time { return c.now }

func (c *steppingClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

type reportLog struct{ totals []int64 }

func (l *reportLog) add(total int64) { l.totals = append(l.totals, total) }

func (l *reportLog) last() int64 {
	if len(l.totals) == 0 {
		return 0
	}
	return l.totals[len(l.totals)-1]
}

func countedBody(source io.Reader) (*countingBody, *steppingClock, *reportLog) {
	clock, reports := &steppingClock{now: time.Date(2026, 12, 7, 14, 25, 0, 0, time.UTC)}, &reportLog{}
	return newCountingBody(io.NopCloser(source), clock.Now, reports.add), clock, reports
}

func TestCountingBody_ReportsTheExactTotalAndLeavesTheBytesAlone(t *testing.T) {
	sizes := []int{0, 1, uploadReportBytes - 1, uploadReportBytes, uploadReportBytes + 1, 3*uploadReportBytes + 17}
	for _, size := range sizes {
		payload := bytes.Repeat([]byte{0xa5}, size)
		body, _, reports := countedBody(bytes.NewReader(payload))

		got, err := io.ReadAll(body)

		if err != nil || !bytes.Equal(got, payload) {
			t.Errorf("size %d: read %d bytes, err %v, want the body unchanged", size, len(got), err)
		}
		if reports.last() != int64(size) || body.n != int64(size) {
			t.Errorf("size %d: last reported total = %d, counted %d, want %d for both", size, reports.last(), body.n, size)
		}
	}
}

func TestCountingBody_ReportsAFastUploadOncePer64KiB(t *testing.T) {
	const chunk, chunks = 4 << 10, 256
	body, _, reports := countedBody(bytes.NewReader(make([]byte, chunk*chunks)))

	buf := make([]byte, chunk)
	for {
		if _, err := body.Read(buf); err != nil {
			break
		}
	}

	if want := chunk * chunks / uploadReportBytes; len(reports.totals) != want {
		t.Errorf("reports = %d, want %d for %d reads", len(reports.totals), want, chunks)
	}
	if reports.last() != chunk*chunks {
		t.Errorf("last reported total = %d, want %d", reports.last(), chunk*chunks)
	}
}

func TestCountingBody_ReportsASlowUploadAtMostEveryQuarterSecond(t *testing.T) {
	body, clock, reports := countedBody(iotest.OneByteReader(bytes.NewReader(make([]byte, 10))))

	buf := make([]byte, 16)
	for {
		clock.Advance(100 * time.Millisecond)
		if _, err := body.Read(buf); err != nil {
			break
		}
	}

	want := []int64{3, 6, 9, 10}
	if len(reports.totals) != len(want) {
		t.Fatalf("reported totals = %v, want %v", reports.totals, want)
	}
	for i := range want {
		if reports.totals[i] != want[i] {
			t.Fatalf("reported totals = %v, want %v", reports.totals, want)
		}
	}
}

func TestCountingBody_PassesErrorsAndEOFThrough(t *testing.T) {
	broken := errors.New("connection reset")
	tests := []struct {
		name    string
		source  io.Reader
		wantN   int
		wantErr error
	}{
		{"an error with the bytes read before it", io.MultiReader(bytes.NewReader([]byte("abc")), iotest.ErrReader(broken)), 3, broken},
		{"EOF together with the last bytes", iotest.DataErrReader(bytes.NewReader([]byte("abc"))), 3, nil},
		{"a timeout", iotest.TimeoutReader(bytes.NewReader([]byte("abcdef"))), 6, iotest.ErrTimeout},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body, _, reports := countedBody(tc.source)

			got, err := io.ReadAll(body)

			if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			if len(got) != tc.wantN || reports.last() != int64(tc.wantN) {
				t.Errorf("read %d bytes and reported %d, want %d for both", len(got), reports.last(), tc.wantN)
			}
		})
	}
}

func TestCountingBody_ReturnsEOFItselfNotACopy(t *testing.T) {
	body, _, _ := countedBody(bytes.NewReader(nil))

	_, err := body.Read(make([]byte, 8))

	if err != io.EOF {
		t.Errorf("err = %v, want io.EOF itself", err)
	}
}

func BenchmarkCountingBody_64MiBUpload(b *testing.B) {
	payload := make([]byte, 64<<20)
	buf := make([]byte, 32<<10)
	read := func(b *testing.B, wrap func(io.ReadCloser) io.Reader) {
		b.SetBytes(int64(len(payload)))
		for b.Loop() {
			if _, err := io.CopyBuffer(io.Discard, struct{ io.Reader }{wrap(io.NopCloser(bytes.NewReader(payload)))}, buf); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.Run("plain", func(b *testing.B) { read(b, func(r io.ReadCloser) io.Reader { return r }) })
	b.Run("counted", func(b *testing.B) {
		_, svc, _ := newRealSyncRouter(b)
		dev := domain.DeviceInfo{ID: "phone"}
		defer svc.ObserveSyncRequest("key1", dev)()
		progress := svc.TrackSyncRequest("key1", dev, sync.UploadInfo{})
		if open, err := svc.SyncProgress(context.Background(), "key1"); err != nil || len(open) != 1 {
			b.Fatalf("progress = %+v, %v, want the tracked request", open, err)
		}
		read(b, func(r io.ReadCloser) io.Reader { return newCountingBody(r, time.Now, progress.Received) })
	})
}
