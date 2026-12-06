package notification

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

const (
	notifiedChangeKinds = 4
	changeSeparator     = " · "
	moreChanges         = " and more"

	millisPerSecond = 1000
	millisPerMinute = 60 * millisPerSecond
)

type changeCount struct {
	count func(domain.SyncChanges) int
	one   string
	other string
}

var listedChanges = []changeCount{
	{func(c domain.SyncChanges) int { return c.ChaptersRead }, "chapter read", "chapters read"},
	{func(c domain.SyncChanges) int { return c.MangaAdded }, "manga added", "manga added"},
	{func(c domain.SyncChanges) int { return c.MangaRemoved }, "manga removed", "manga removed"},
	{func(c domain.SyncChanges) int { return c.ChaptersAdded }, "chapter added", "chapters added"},
	{func(c domain.SyncChanges) int { return c.CategoriesAdded }, "category added", "categories added"},
	{func(c domain.SyncChanges) int { return c.CategoriesRenamed }, "category renamed", "categories renamed"},
	{func(c domain.SyncChanges) int { return c.CategoriesRemoved }, "category removed", "categories removed"},
}

func describeChanges(changes domain.SyncChanges, limit int) string {
	var parts []string
	for _, listed := range listedChanges {
		n := listed.count(changes)
		if n <= 0 {
			continue
		}
		noun := listed.other
		if n == 1 {
			noun = listed.one
		}
		parts = append(parts, groupThousands(n)+" "+noun)
	}
	if limit > 0 && len(parts) > limit {
		return strings.Join(parts[:limit], changeSeparator) + moreChanges
	}

	return strings.Join(parts, changeSeparator)
}

func groupThousands(n int) string {
	digits := strconv.Itoa(n)
	var out strings.Builder
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(digit)
	}

	return out.String()
}

func formatDuration(milliseconds int64) string {
	ms := max(milliseconds, 0)
	if ms < millisPerSecond {
		return fmt.Sprintf("%d ms", ms)
	}
	if ms < millisPerMinute {
		tenths := ms / 100
		return fmt.Sprintf("%d.%d s", tenths/10, tenths%10)
	}
	minutes, seconds := ms/millisPerMinute, ms%millisPerMinute/millisPerSecond
	if seconds == 0 {
		return fmt.Sprintf("%d min", minutes)
	}

	return fmt.Sprintf("%d min %d s", minutes, seconds)
}

func changesLine(payload domain.NotificationPayload) string {
	if payload.Sync == nil {
		return ""
	}

	return describeChanges(payload.Sync.Changes, notifiedChangeKinds)
}

func duration(payload domain.NotificationPayload) string {
	if payload.Sync == nil {
		return ""
	}

	return formatDuration(payload.Sync.DurationMS)
}

func tookLine(payload domain.NotificationPayload) string {
	if payload.Sync == nil {
		return ""
	}

	return "Took " + duration(payload)
}

func isRoutine(event domain.NotificationEvent) bool {
	switch event {
	case domain.NotificationEventSyncStarted, domain.NotificationEventSyncSuccess, domain.NotificationEventSyncCancelled:
		return true
	}

	return false
}

func isQuiet(settings domain.Notification, event domain.NotificationEvent) bool {
	return settings.QuietRoutine && isRoutine(event)
}
