package notification

import (
	"fmt"
	"math"
	"net/url"
	"slices"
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
	if payload.Failure != nil && payload.Failure.Cause == "" {
		failure := *payload.Failure
		failure.Cause = failureCause(failure.Detail)
		payload.Failure = &failure
	}
	if payload.Title == "" {
		payload.Title, payload.Summary = compose(payload, plainWording())
	}
	if payload.Link == "" {
		payload.Link = o.link(event)
	}

	return payload
}

func (o Options) link(event domain.NotificationEvent) string {
	if o.PublicURL == "" {
		return ""
	}

	root, err := url.Parse(o.PublicURL)
	if err != nil || root.Host == "" {
		return ""
	}

	path := strings.Trim(root.Path, "/")
	base := strings.Trim(o.BaseURL, "/")
	if base != "" && path != base && !strings.HasSuffix(path, "/"+base) {
		path = strings.Trim(path+"/"+base, "/")
	}

	root.Path = "/" + strings.Trim(path+"/"+pageFor(event), "/")
	root.RawPath = ""

	return root.String()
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
	sample := func(event domain.NotificationEvent, failure *domain.NotificationFailure, sync *domain.NotificationSync) domain.NotificationPayload {
		payload := o.prepare(event, domain.NotificationPayload{
			Timestamp: now,
			Key:       &domain.NotificationKey{Name: "phone"},
			Device:    &domain.NotificationDevice{Name: "Pixel 9", AppName: "TachiyomiSY", AppVersion: "1.12.0"},
			Protocol:  "v2",
			Failure:   failure,
			Sync:      sync,
		})
		payload.Title = testPrefix + payload.Title

		return payload
	}

	return []domain.NotificationPayload{
		sample(domain.NotificationEventSyncSuccess, nil, &domain.NotificationSync{
			Kind:          domain.SyncLogKindDelta,
			DurationMS:    3200,
			UploadedItems: 15,
			Changes:       domain.SyncChanges{ChaptersChanged: 12, ChaptersRead: 12, MangaAdded: 2, CategoriesChanged: 1, CategoriesRenamed: 1},
		}),
		sample(domain.NotificationEventSyncFailed, &domain.NotificationFailure{Detail: "Failed to sync: 502 Bad Gateway"}, nil),
	}
}

type wording struct {
	name func(string) string
	text func(string) string
}

func plainWording() wording {
	return wording{name: asIs, text: asIs}
}

func asIs(text string) string {
	return text
}

func compose(payload domain.NotificationPayload, style wording) (title string, summary string) {
	switch payload.Event {
	case domain.NotificationEventSyncStarted:
		return "Sync started", syncSentence(payload, "started syncing", style, "")
	case domain.NotificationEventSyncSuccess:
		return "Sync completed", syncSentence(payload, "finished syncing", style, timeTaken(payload.Sync))
	case domain.NotificationEventSyncFailed:
		return "Sync failed", syncSentence(payload, "could not sync", style, "")
	case domain.NotificationEventSyncError:
		return "Sync error", syncSentence(payload, "ran into an error while syncing", style, "")
	case domain.NotificationEventSyncCancelled:
		return "Sync cancelled", syncSentence(payload, "cancelled the sync", style, "")
	case domain.NotificationEventAppUpdateAvailable:
		return "Update available", updateSentence(payload.Update, style)
	case domain.NotificationEventPasswordChanged:
		return "Password changed", "The web UI password was changed."
	case domain.NotificationEventPasskeyAdded:
		return "Passkey added", passkeySentence(payload.Passkey, style)
	case domain.NotificationEventLoginBlocked:
		return "Login blocked", loginBlockSentence(payload.LoginBlock, style)
	}

	return "Notification", "SyncYomi sent a notification."
}

func styledSummary(payload domain.NotificationPayload, style wording) string {
	if _, plain := compose(payload, plainWording()); plain != payload.Summary {
		return style.text(payload.Summary)
	}

	_, styled := compose(payload, style)

	return styled
}

func deviceName(payload domain.NotificationPayload) string {
	if payload.Device == nil {
		return ""
	}

	return strings.TrimSpace(payload.Device.Name)
}

func keyName(payload domain.NotificationPayload) string {
	if payload.Key == nil {
		return ""
	}

	return strings.TrimSpace(payload.Key.Name)
}

func canBecomeMentionOrLink(name string) bool {
	return strings.ContainsAny(name, "@#/:.$<")
}

func syncSentence(payload domain.NotificationPayload, did string, style wording, ending string) string {
	device := unnamedDevice
	if name := deviceName(payload); name != "" {
		device = style.name(name)
	}
	if key := keyName(payload); key != "" {
		return fmt.Sprintf("%s %s to %s%s.", device, did, style.name(key), ending)
	}

	return fmt.Sprintf("%s %s%s.", device, did, ending)
}

func timeTaken(sync *domain.NotificationSync) string {
	if sync == nil {
		return ""
	}

	return " in " + formatDuration(sync.DurationMS)
}

func updateSentence(update *domain.NotificationUpdate, style wording) string {
	if update == nil || update.NewVersion == "" {
		return "A new version of SyncYomi is available."
	}

	available := "SyncYomi " + style.text(strings.TrimPrefix(update.NewVersion, "v")) + " is available"
	if update.CurrentVersion == "" {
		return available + "."
	}

	return available + ", you run " + style.text(strings.TrimPrefix(update.CurrentVersion, "v")) + "."
}

func passkeySentence(passkey *domain.NotificationPasskey, style wording) string {
	if passkey == nil || strings.TrimSpace(passkey.Name) == "" {
		return "A passkey was added for the web UI."
	}

	return fmt.Sprintf("A passkey named %s was added for the web UI.", style.name(strings.TrimSpace(passkey.Name)))
}

func loginBlockSentence(block *domain.NotificationLoginBlock, style wording) string {
	if block == nil || strings.TrimSpace(block.Address) == "" {
		return "An address was blocked after too many failed logins."
	}

	address := style.name(strings.TrimSpace(block.Address))
	if block.Duration <= 0 {
		return address + " was blocked after too many failed logins."
	}

	return fmt.Sprintf("%s is blocked for %s after too many failed logins.", address, blockLength(block.Duration))
}

func blockLength(duration time.Duration) string {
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

	return strings.TrimSpace(strings.TrimSpace(device.AppName) + " " + strings.TrimSpace(device.AppVersion))
}

func subscribed(settings domain.Notification, event domain.NotificationEvent) bool {
	return settings.Enabled && slices.Contains(settings.Events, string(event))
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
	Sync       *domain.NotificationSync    `json:"sync,omitempty"`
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
		Sync:     payload.Sync,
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
