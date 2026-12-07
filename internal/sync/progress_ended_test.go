package sync

import (
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func TestProgress_AnEndedHandleReportsNothingMore(t *testing.T) {
	hooks := map[string]func(p *RequestProgress){
		"receiving": func(p *RequestProgress) {
			p.Receiving(UploadInfo{Full: true, Part: &Part{Index: 0, Count: 4}, ExpectedBytes: 900})
		},
		"received": func(p *RequestProgress) { p.Received(900) },
		"merging":  func(p *RequestProgress) { p.Merging() },
		"sending":  func(p *RequestProgress) { p.Sending() },
		"answered": func(p *RequestProgress) { p.Answered() },
		"end":      func(p *RequestProgress) { p.End() },
	}

	for name, hook := range hooks {
		t.Run(name, func(t *testing.T) {
			tracker, _, _ := newTestTracker()
			request := tracker.beginRequest(zerolog.Nop(), "key1", phone)
			request.End()
			want := onlyProgress(t, tracker)

			hook(request)

			got := onlyProgress(t, tracker)
			if got != want || got.Kind != domain.SyncLogKindDelta || got.Parts != nil || got.Upload != (domain.SyncProgressUpload{}) {
				t.Errorf("progress after %s on an ended handle: %+v\nwant it unchanged: %+v", name, got, want)
			}
		})
	}
}
