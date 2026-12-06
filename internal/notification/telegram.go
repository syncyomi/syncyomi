package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"unicode/utf16"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

const (
	telegramTextLimit    = 4096
	telegramTitleLimit   = 256
	telegramSummaryLimit = 1024
	telegramCauseLimit   = 512
	telegramNameLimit    = 64
	telegramDetailFloor  = 16
	telegramLinkLabel    = "Open SyncYomi"
)

type telegramMessage struct {
	ChatID              string              `json:"chat_id"`
	Text                string              `json:"text"`
	ParseMode           string              `json:"parse_mode"`
	LinkPreviewOptions  telegramLinkPreview `json:"link_preview_options"`
	DisableNotification bool                `json:"disable_notification,omitempty"`
}

type telegramLinkPreview struct {
	IsDisabled bool `json:"is_disabled"`
}

type telegramSender struct {
	poster
	log      zerolog.Logger
	Settings domain.Notification
	baseURL  string
}

func NewTelegramSender(log zerolog.Logger, settings domain.Notification) domain.NotificationSender {
	return &telegramSender{
		poster:   newPoster(),
		log:      log.With().Str("sender", "telegram").Str("name", settings.Name).Logger(),
		Settings: settings,
		baseURL:  "https://api.telegram.org",
	}
}

func (s *telegramSender) Send(ctx context.Context, payload domain.NotificationPayload) error {
	d := newDelivery(s.log, payload.Event, tokenSecrets(s.Settings.Token)...)

	body, err := json.Marshal(telegramMessage{
		ChatID:              s.Settings.Channel,
		Text:                telegramText(payload),
		ParseMode:           "HTML",
		LinkPreviewOptions:  telegramLinkPreview{IsDisabled: true},
		DisableNotification: isQuiet(s.Settings, payload.Event),
	})
	if err != nil {
		return d.fail("could not marshal data", err, "")
	}

	return s.post(ctx, d, outgoing{
		url:       fmt.Sprintf("%s/bot%v/sendMessage", s.baseURL, s.Settings.Token),
		headers:   map[string]string{"Content-Type": "application/json"},
		body:      body,
		delivered: onlyOK,
	})
}

func (s *telegramSender) CanSend(event domain.NotificationEvent) bool {
	return subscribed(s.Settings, event) && s.Settings.Token != "" && s.Settings.Channel != ""
}

func telegramText(payload domain.NotificationPayload) string {
	style := wording{name: telegramName, text: func(text string) string { return telegramEscape(text, telegramSummaryLimit) }}
	head := joinLines(
		"<b>"+telegramEscape(payload.Title, telegramTitleLimit)+"</b>",
		styledSummary(payload, style),
		telegramEscape(cause(payload), telegramCauseLimit),
		telegramNames(payload),
		telegramChanges(payload),
		tookLine(payload),
	)

	link := ""
	if payload.Link != "" {
		link = fmt.Sprintf(`<a href="%s">%s</a>`, html.EscapeString(payload.Link), telegramLinkLabel)
	}

	const codeOpen, codeClose = "<code>", "</code>"
	room := telegramTextLimit - telegramSize(joinLines(head, codeOpen+codeClose, link))
	code := ""
	if raw := detail(payload); raw != "" && room >= telegramDetailFloor {
		code = codeOpen + telegramEscape(raw, room) + codeClose
	}

	return joinLines(head, code, link)
}

func telegramNames(payload domain.NotificationPayload) string {
	var names []string
	if device := deviceName(payload); device != "" {
		names = append(names, "Device: "+telegramName(device))
	}
	if key := keyName(payload); key != "" {
		names = append(names, "Key: "+telegramName(key))
	}

	return strings.Join(names, " · ")
}

func telegramChanges(payload domain.NotificationPayload) string {
	line := changesLine(payload)
	if line == "" {
		return ""
	}

	return "Changes: " + telegramEscape(line, telegramSummaryLimit)
}

// telegramName shows a name as code when Telegram would otherwise turn it into a mention, hashtag, command or link.
func telegramName(name string) string {
	escaped := telegramEscape(name, telegramNameLimit)
	if canBecomeMentionOrLink(name) {
		return "<code>" + escaped + "</code>"
	}

	return escaped
}

func telegramEscape(text string, limit int) string {
	return escapeWithin(text, limit, func(r rune) string { return html.EscapeString(string(r)) }, telegramSize)
}

// telegramSize counts UTF-16 code units, the unit of Telegram's message length limit.
func telegramSize(text string) int {
	return len(utf16.Encode([]rune(text)))
}
