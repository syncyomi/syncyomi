package notification

import (
	"encoding/json"
	"fmt"
	"html"
	"slices"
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
	telegramNameLimit    = 128
	telegramDetailFloor  = 16
	telegramLinkLabel    = "Open SyncYomi"
)

type telegramMessage struct {
	ChatID    string `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode"`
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

func (s *telegramSender) Send(event domain.NotificationEvent, payload domain.NotificationPayload) error {
	d := newDelivery(s.log, event, tokenSecrets(s.Settings.Token)...)

	body, err := json.Marshal(telegramMessage{
		ChatID:    s.Settings.Channel,
		Text:      telegramText(payload),
		ParseMode: "HTML",
	})
	if err != nil {
		return d.fail("could not marshal data", err, "")
	}

	return s.post(d, outgoing{
		url:       fmt.Sprintf("%s/bot%v/sendMessage", s.baseURL, s.Settings.Token),
		headers:   map[string]string{"Content-Type": "application/json"},
		body:      body,
		delivered: onlyOK,
	})
}

func (s *telegramSender) CanSend(event domain.NotificationEvent) bool {
	return s.Settings.Enabled && s.Settings.Token != "" && s.Settings.Channel != "" &&
		slices.Contains(s.Settings.Events, string(event))
}

func telegramText(payload domain.NotificationPayload) string {
	head := joinLines(
		"<b>"+telegramEscape(payload.Title, telegramTitleLimit)+"</b>",
		telegramEscape(payload.Summary, telegramSummaryLimit),
		telegramEscape(cause(payload), telegramCauseLimit),
		telegramNames(payload),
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
	if payload.Device != nil && payload.Device.Name != "" {
		names = append(names, "Device: "+telegramEscape(payload.Device.Name, telegramNameLimit))
	}
	if payload.Key != nil && payload.Key.Name != "" {
		names = append(names, "Key: "+telegramEscape(payload.Key.Name, telegramNameLimit))
	}

	return strings.Join(names, " · ")
}

func telegramEscape(text string, limit int) string {
	return escapeWithin(text, limit, func(r rune) string { return html.EscapeString(string(r)) }, telegramSize)
}

// telegramSize counts UTF-16 code units, the unit of Telegram's message length limit.
func telegramSize(text string) int {
	return len(utf16.Encode([]rune(text)))
}
