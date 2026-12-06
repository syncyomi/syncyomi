package notification

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

const (
	discordUsername         = "SyncYomi"
	discordTitleLimit       = 256
	discordDescriptionLimit = 4096
	discordFieldLimit       = 1024
	discordNameLimit        = 100
	discordEmbedLimit       = 6000
	discordCodeOpen         = "```\n"
	discordCodeClose        = "\n```"

	discordBlue   = 0x58b9ff
	discordRed    = 0xed4245
	discordGreen  = 0x57f287
	discordGray   = 0x99aab5
	discordYellow = 0xffff00
)

// discordSilent is the SUPPRESS_NOTIFICATIONS message flag, which posts without a push or desktop notification.
const discordSilent = 1 << 12

type discordMessage struct {
	Username        string                 `json:"username"`
	Embeds          []discordEmbed         `json:"embeds"`
	AllowedMentions discordAllowedMentions `json:"allowed_mentions"`
	Flags           int                    `json:"flags,omitempty"`
}

type discordAllowedMentions struct {
	Parse []string `json:"parse"`
}

type discordEmbed struct {
	Title       string         `json:"title"`
	URL         string         `json:"url,omitempty"`
	Description string         `json:"description"`
	Color       int            `json:"color"`
	Fields      []discordField `json:"fields,omitempty"`
	Timestamp   string         `json:"timestamp"`
	Footer      discordFooter  `json:"footer"`
}

type discordField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

type discordFooter struct {
	Text string `json:"text"`
}

type discordSender struct {
	poster
	log      zerolog.Logger
	Settings domain.Notification
	version  string
}

func NewDiscordSender(log zerolog.Logger, settings domain.Notification, version string) domain.NotificationSender {
	return &discordSender{
		poster:   newPoster(),
		log:      log.With().Str("sender", "discord").Str("name", settings.Name).Logger(),
		Settings: settings,
		version:  version,
	}
}

func (a *discordSender) Send(ctx context.Context, payload domain.NotificationPayload) error {
	d := newDelivery(a.log, payload.Event, urlSecrets(a.Settings.Webhook)...)

	message := discordMessage{
		Username:        discordUsername,
		Embeds:          []discordEmbed{a.buildEmbed(payload)},
		AllowedMentions: discordAllowedMentions{Parse: []string{}},
	}
	if isQuiet(a.Settings, payload.Event) {
		message.Flags = discordSilent
	}

	body, err := json.Marshal(message)
	if err != nil {
		return d.fail("could not marshal data", err, "")
	}

	return a.post(ctx, d, outgoing{
		url:       a.Settings.Webhook,
		headers:   map[string]string{"Content-Type": "application/json"},
		body:      body,
		delivered: anySuccess,
	})
}

func (a *discordSender) CanSend(event domain.NotificationEvent) bool {
	return subscribed(a.Settings, event) && a.Settings.Webhook != ""
}

func (a *discordSender) buildEmbed(payload domain.NotificationPayload) discordEmbed {
	embed := discordEmbed{
		Title:     discordText(payload.Title, discordTitleLimit),
		URL:       payload.Link,
		Color:     discordColor(payload.Event),
		Fields:    discordFields(payload),
		Timestamp: payload.Timestamp.UTC().Format(time.RFC3339),
		Footer:    discordFooter{Text: strings.TrimSpace(discordUsername + " " + a.version)},
	}

	used := utf8.RuneCountInString(embed.Title) + utf8.RuneCountInString(embed.Footer.Text)
	for _, field := range embed.Fields {
		used += utf8.RuneCountInString(field.Name) + utf8.RuneCountInString(field.Value)
	}
	room := min(discordDescriptionLimit, discordEmbedLimit-used)

	style := wording{name: discordName, text: func(text string) string { return discordText(text, room) }}
	summary := styledSummary(payload, style)
	embed.Description = summary
	if left := room - utf8.RuneCountInString(summary) - 1; left > 0 {
		embed.Description = joinLines(summary, discordText(cause(payload), left))
	}

	return embed
}

func discordFields(payload domain.NotificationPayload) []discordField {
	var fields []discordField
	inline := func(name, value string) {
		if value != "" {
			fields = append(fields, discordField{Name: name, Value: value, Inline: true})
		}
	}

	if device := deviceName(payload); device != "" {
		inline("Device", discordName(device))
	}
	if key := keyName(payload); key != "" {
		inline("Key", discordName(key))
	}
	inline("App", discordText(appLabel(payload.Device), discordFieldLimit))
	inline("Duration", duration(payload))
	if changes := changesLine(payload); changes != "" {
		fields = append(fields, discordField{Name: "Changes", Value: discordText(changes, discordFieldLimit)})
	}

	if raw := detail(payload); raw != "" {
		room := discordFieldLimit - utf8.RuneCountInString(discordCodeOpen+discordCodeClose)
		code := escapeWithin(raw, room, discordCodeRune, utf8.RuneCountInString)
		fields = append(fields, discordField{Name: "Details", Value: discordCodeOpen + code + discordCodeClose})
	}

	return fields
}

// discordName shows a name as inline code when Discord would otherwise turn it into a link or a mention.
func discordName(name string) string {
	if !canBecomeMentionOrLink(name) {
		return discordText(name, discordNameLimit)
	}

	return "`" + strings.ReplaceAll(cutRunes(name, discordNameLimit), "`", "'") + "`"
}

func discordColor(event domain.NotificationEvent) int {
	switch event {
	case domain.NotificationEventSyncStarted:
		return discordYellow
	case domain.NotificationEventSyncSuccess:
		return discordGreen
	case domain.NotificationEventSyncFailed, domain.NotificationEventSyncError, domain.NotificationEventLoginBlocked:
		return discordRed
	case domain.NotificationEventSyncCancelled:
		return discordGray
	}

	return discordBlue
}

func discordText(text string, limit int) string {
	return escapeWithin(text, limit, discordMarkdownRune, utf8.RuneCountInString)
}

func discordMarkdownRune(r rune) string {
	if strings.ContainsRune("\\*_~`|[]>#", r) {
		return `\` + string(r)
	}

	return string(r)
}

// discordCodeRune follows a backtick with a zero-width space, since Discord has no escape for a fence inside a code block.
func discordCodeRune(r rune) string {
	if r == '`' {
		return "`​"
	}

	return string(r)
}
