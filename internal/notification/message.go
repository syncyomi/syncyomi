package notification

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

type Options struct {
	Version   string
	PublicURL string
	BaseURL   string
}

const (
	keysPage     = "keys"
	whatsNewPage = "whats-new"
	settingsPage = "settings"

	unnamedDevice = "A device"
	testPrefix    = "Test: "
	ellipsis      = "…"
)

func (o Options) prepare(event domain.NotificationEvent, payload domain.NotificationPayload) domain.NotificationPayload {
	payload.Event = event
	if payload.Timestamp.IsZero() {
		payload.Timestamp = time.Now()
	}
	if payload.Failure != nil && payload.Failure.Cause == "" {
		failure := *payload.Failure
		failure.Cause = failureCause(failure.Detail)
		payload.Failure = &failure
	}
	if payload.Title == "" {
		payload.Title, payload.Summary = compose(payload)
	}
	if payload.Link == "" {
		payload.Link = o.link(event)
	}

	return payload
}

func (o Options) link(event domain.NotificationEvent) string {
	root := strings.TrimRight(o.PublicURL, "/")
	if root == "" {
		return ""
	}

	if base := strings.Trim(o.BaseURL, "/"); base != "" && !strings.HasSuffix(root, "/"+base) {
		root += "/" + base
	}

	return root + "/" + pageFor(event)
}

func pageFor(event domain.NotificationEvent) string {
	switch event {
	case domain.NotificationEventAppUpdateAvailable:
		return whatsNewPage
	case domain.NotificationEventPasswordChanged, domain.NotificationEventPasskeyAdded, domain.NotificationEventLoginBlocked:
		return settingsPage
	}

	return keysPage
}

func (o Options) samples(now time.Time) []domain.NotificationPayload {
	sample := func(event domain.NotificationEvent, failure *domain.NotificationFailure) domain.NotificationPayload {
		payload := o.prepare(event, domain.NotificationPayload{
			Timestamp: now,
			Key:       &domain.NotificationKey{Name: "phone"},
			Device:    &domain.NotificationDevice{Name: "Pixel 9", AppName: "TachiyomiSY", AppVersion: "1.12.0"},
			Protocol:  "v2",
			Failure:   failure,
		})
		payload.Title = testPrefix + payload.Title

		return payload
	}

	return []domain.NotificationPayload{
		sample(domain.NotificationEventSyncSuccess, nil),
		sample(domain.NotificationEventSyncFailed, &domain.NotificationFailure{Detail: "Failed to sync: 502 Bad Gateway"}),
	}
}

func compose(payload domain.NotificationPayload) (title string, summary string) {
	switch payload.Event {
	case domain.NotificationEventSyncStarted:
		return "Sync started", syncSentence(payload, "started syncing")
	case domain.NotificationEventSyncSuccess:
		return "Sync completed", syncSentence(payload, "finished syncing")
	case domain.NotificationEventSyncFailed:
		return "Sync failed", syncSentence(payload, "could not sync")
	case domain.NotificationEventSyncError:
		return "Sync error", syncSentence(payload, "ran into an error while syncing")
	case domain.NotificationEventSyncCancelled:
		return "Sync cancelled", syncSentence(payload, "cancelled the sync")
	case domain.NotificationEventAppUpdateAvailable:
		return "Update available", updateSentence(payload.Update)
	case domain.NotificationEventPasswordChanged:
		return "Password changed", "The web UI password was changed. All other sessions were signed out."
	case domain.NotificationEventPasskeyAdded:
		return "Passkey added", passkeySentence(payload.Passkey)
	case domain.NotificationEventLoginBlocked:
		return "Login blocked", loginBlockSentence(payload.LoginBlock)
	}

	return "Notification", "SyncYomi sent a notification."
}

func syncSentence(payload domain.NotificationPayload, did string) string {
	device := unnamedDevice
	if payload.Device != nil && payload.Device.Name != "" {
		device = payload.Device.Name
	}
	if payload.Key == nil || payload.Key.Name == "" {
		return fmt.Sprintf("%s %s.", device, did)
	}

	return fmt.Sprintf("%s %s to %s.", device, did, payload.Key.Name)
}

func updateSentence(update *domain.NotificationUpdate) string {
	if update == nil || update.NewVersion == "" {
		return "A new version of SyncYomi is available."
	}

	available := fmt.Sprintf("SyncYomi %s is available.", strings.TrimPrefix(update.NewVersion, "v"))
	if update.CurrentVersion == "" {
		return available
	}

	return fmt.Sprintf("%s This server runs %s.", available, strings.TrimPrefix(update.CurrentVersion, "v"))
}

func passkeySentence(passkey *domain.NotificationPasskey) string {
	if passkey == nil || passkey.Name == "" {
		return "A passkey was added for the web UI."
	}

	return fmt.Sprintf("A passkey named %s was added for the web UI.", passkey.Name)
}

func loginBlockSentence(block *domain.NotificationLoginBlock) string {
	if block == nil || block.Address == "" {
		return "Too many failed logins. The address is blocked for a while."
	}

	return fmt.Sprintf("Too many failed logins from %s. It is blocked for %s.", block.Address, blockLength(block.Duration))
}

func blockLength(duration time.Duration) string {
	if duration <= 0 {
		return "a while"
	}

	minutes := int(math.Ceil(duration.Minutes()))
	if minutes == 1 {
		return "1 minute"
	}

	return fmt.Sprintf("%d minutes", minutes)
}

func cause(payload domain.NotificationPayload) string {
	if payload.Failure == nil {
		return ""
	}

	return payload.Failure.Cause
}

func detail(payload domain.NotificationPayload) string {
	if payload.Failure == nil {
		return ""
	}

	return strings.TrimSpace(payload.Failure.Detail)
}

func summaryWithCause(payload domain.NotificationPayload) string {
	if cause(payload) == "" {
		return payload.Summary
	}

	return payload.Summary + " " + cause(payload)
}

func appLabel(device *domain.NotificationDevice) string {
	if device == nil {
		return ""
	}

	return strings.TrimSpace(device.AppName + " " + device.AppVersion)
}

func joinLines(lines ...string) string {
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if line != "" {
			kept = append(kept, line)
		}
	}

	return strings.Join(kept, "\n")
}

func cutRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	if limit <= 0 {
		return ""
	}

	return string([]rune(text)[:limit-1]) + ellipsis
}

func escapeWithin(text string, limit int, escape func(rune) string, size func(string) int) string {
	var (
		out  strings.Builder
		used int
		room = limit - size(ellipsis)
	)

	for i, r := range text {
		piece := escape(r)
		used += size(piece)
		if used > room && used+escapedSize(text[i+utf8.RuneLen(r):], escape, size) > limit {
			return out.String() + ellipsis
		}
		out.WriteString(piece)
	}

	return out.String()
}

func escapedSize(text string, escape func(rune) string, size func(string) int) int {
	total := 0
	for _, r := range text {
		total += size(escape(r))
	}

	return total
}

func cutBytes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}

	end := limit - len(ellipsis)
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}

	return text[:max(end, 0)] + ellipsis
}

type structuredParts struct {
	Protocol   string                      `json:"protocol,omitempty"`
	Key        *domain.NotificationKey     `json:"key,omitempty"`
	Device     *domain.NotificationDevice  `json:"device,omitempty"`
	Failure    *domain.NotificationFailure `json:"failure,omitempty"`
	Update     *domain.NotificationUpdate  `json:"update,omitempty"`
	LoginBlock *loginBlockPart             `json:"login_block,omitempty"`
	Passkey    *domain.NotificationPasskey `json:"passkey,omitempty"`
	Link       string                      `json:"link,omitempty"`
}

type loginBlockPart struct {
	Address         string `json:"address"`
	DurationSeconds int    `json:"duration_seconds,omitempty"`
}

func structured(payload domain.NotificationPayload) structuredParts {
	parts := structuredParts{
		Protocol: payload.Protocol,
		Key:      payload.Key,
		Device:   payload.Device,
		Failure:  payload.Failure,
		Update:   payload.Update,
		Passkey:  payload.Passkey,
		Link:     payload.Link,
	}
	if payload.LoginBlock != nil {
		parts.LoginBlock = &loginBlockPart{
			Address:         payload.LoginBlock.Address,
			DurationSeconds: int(math.Ceil(payload.LoginBlock.Duration.Seconds())),
		}
	}

	return parts
}
