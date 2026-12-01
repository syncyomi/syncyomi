package sync

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rs/zerolog"
)

type mergeTrace struct {
	started time.Time
	lapFrom time.Time

	device string
	full   bool
	cursor int64
	part   *Part

	uploadedItems int
	written       int
	tombstones    int

	lockWait time.Duration
	settle   time.Duration
	prepare  time.Duration
	write    time.Duration
	respond  time.Duration
}

func startMergeTrace(req MergeRequest) *mergeTrace {
	now := time.Now()
	return &mergeTrace{started: now, lapFrom: now, device: req.Device.Key(), full: req.Full, cursor: req.Cursor, part: req.Part}
}

func (t *mergeTrace) restartLap() {
	t.lapFrom = time.Now()
}

func (t *mergeTrace) lap(phase *time.Duration) {
	now := time.Now()
	*phase = now.Sub(t.lapFrom)
	t.lapFrom = now
}

func (t *mergeTrace) finish(log zerolog.Logger, resp **MergeResponse, err *error) {
	if recovered := recover(); recovered != nil {
		t.emit(log, nil, fmt.Errorf("merge panicked: %v", recovered))
		panic(recovered)
	}
	t.emit(log, *resp, *err)
}

func (t *mergeTrace) emit(log zerolog.Logger, resp *MergeResponse, err error) {
	event := eventFor(log, err).
		Str("device", t.device).
		Bool("full", t.full).
		Int64("cursor", t.cursor).
		Int("uploaded_items", t.uploadedItems).
		Int("written", t.written).
		Int("tombstones", t.tombstones)
	if t.part != nil {
		event = event.Int("part", t.part.Index).Int("parts", t.part.Count)
	}
	if resp != nil {
		event = event.Int64("seq", resp.Cursor).Int("returned_manga", len(resp.Backup.BackupManga))
	}
	event.
		Dur("lock_wait", t.lockWait).
		Dur("settle", t.settle).
		Dur("prepare", t.prepare).
		Dur("write", t.write).
		Dur("respond", t.respond).
		Dur("total", time.Since(t.started)).
		Msg(messageFor(err))
}

func eventFor(log zerolog.Logger, err error) *zerolog.Event {
	switch {
	case err == nil:
		return log.Info()
	case errors.Is(err, context.Canceled):
		return log.Debug().Err(err)
	case errors.Is(err, ErrBadPayload):
		return log.Warn().Err(err)
	default:
		return log.Error().Err(err)
	}
}

func messageFor(err error) string {
	if err != nil {
		return "merge failed"
	}
	return "merged"
}
