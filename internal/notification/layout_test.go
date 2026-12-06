package notification

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

const sampleLink = "https://sync.example.com/keys"

type sentRequest struct {
	method string
	path   string
	header http.Header
	body   []byte
}

type requestLog struct {
	mu       sync.Mutex
	requests []sentRequest
}

func (l *requestLog) all() []sentRequest {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]sentRequest(nil), l.requests...)
}

func (l *requestLog) only(t *testing.T) sentRequest {
	t.Helper()

	requests := l.all()
	if len(requests) != 1 {
		t.Fatalf("requests: got %d, want 1", len(requests))
	}

	return requests[0]
}

func answeringServer(t *testing.T, answer func(attempt int, w http.ResponseWriter)) (*httptest.Server, *requestLog) {
	t.Helper()

	log := &requestLog{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		log.mu.Lock()
		log.requests = append(log.requests, sentRequest{method: r.Method, path: r.URL.Path, header: r.Header.Clone(), body: body})
		attempt := len(log.requests)
		log.mu.Unlock()
		answer(attempt, w)
	}))
	t.Cleanup(srv.Close)

	return srv, log
}

func acceptingServer(t *testing.T) (*httptest.Server, *requestLog) {
	t.Helper()

	return answeringServer(t, func(int, http.ResponseWriter) {})
}

func fixtureNamed(t *testing.T, name string) senderFixture {
	t.Helper()

	for _, fx := range senderFixtures() {
		if fx.name == name {
			return fx
		}
	}
	t.Fatalf("no sender fixture named %q", name)

	return senderFixture{}
}

func sendTo(t *testing.T, name string, payload domain.NotificationPayload) sentRequest {
	t.Helper()

	srv, log := acceptingServer(t)
	sender := fixtureNamed(t, name).build(zerolog.Nop(), srv.URL)

	if err := sender.Send(t.Context(), payload); err != nil {
		t.Fatalf("Send: unexpected error %v", err)
	}

	return log.only(t)
}

func sampleTime() time.Time {
	return time.Date(2026, 12, 7, 12, 30, 0, 0, time.FixedZone("plus2", 2*60*60))
}

func successPayload() domain.NotificationPayload {
	return domain.NotificationPayload{
		Event:     domain.NotificationEventSyncSuccess,
		Timestamp: sampleTime(),
		Title:     "Sync completed",
		Summary:   "Pixel 9 finished syncing to phone.",
		Key:       &domain.NotificationKey{Name: "phone"},
		Device:    &domain.NotificationDevice{ID: "dev-1", Name: "Pixel 9", AppName: "TachiyomiSY", AppVersion: "1.12.0"},
		Protocol:  "v2",
	}
}

func failurePayload() domain.NotificationPayload {
	payload := successPayload()
	payload.Event = domain.NotificationEventSyncFailed
	payload.Title = "Sync failed"
	payload.Summary = "Pixel 9 could not sync to phone."
	payload.Failure = &domain.NotificationFailure{
		Cause:  "The reverse proxy could not reach SyncYomi.",
		Detail: "Failed to sync: 502 Bad Gateway",
	}
	payload.Link = sampleLink

	return payload
}

func assertJSON(t *testing.T, got []byte, want string) {
	t.Helper()

	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("decode sent body %q: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("decode wanted body %q: %v", want, err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("body:\n got %s\nwant %s", got, want)
	}
}

func assertHeader(t *testing.T, request sentRequest, name, want string) {
	t.Helper()

	if got := request.header.Get(name); got != want {
		t.Errorf("%s: got %q, want %q", name, got, want)
	}
}

func TestDiscordSender_LaysOutACompletedSync(t *testing.T) {
	request := sendTo(t, "discord", successPayload())

	assertHeader(t, request, "Content-Type", "application/json")
	assertJSON(t, request.body, `{
		"username": "SyncYomi",
		"allowed_mentions": {"parse": []},
		"embeds": [{
			"title": "Sync completed",
			"description": "Pixel 9 finished syncing to phone.",
			"color": 5763719,
			"fields": [
				{"name": "Device", "value": "Pixel 9", "inline": true},
				{"name": "Key", "value": "phone", "inline": true},
				{"name": "App", "value": "TachiyomiSY 1.12.0", "inline": true}
			],
			"timestamp": "2026-12-07T10:30:00Z",
			"footer": {"text": "SyncYomi 1.8.1"}
		}]
	}`)
}

func TestDiscordSender_LaysOutAFailedSync(t *testing.T) {
	request := sendTo(t, "discord", failurePayload())

	assertJSON(t, request.body, `{
		"username": "SyncYomi",
		"allowed_mentions": {"parse": []},
		"embeds": [{
			"title": "Sync failed",
			"url": "https://sync.example.com/keys",
			"description": "Pixel 9 could not sync to phone.\nThe reverse proxy could not reach SyncYomi.",
			"color": 15548997,
			"fields": [
				{"name": "Device", "value": "Pixel 9", "inline": true},
				{"name": "Key", "value": "phone", "inline": true},
				{"name": "App", "value": "TachiyomiSY 1.12.0", "inline": true},
				{"name": "Details", "value": "`+"```"+`\nFailed to sync: 502 Bad Gateway\n`+"```"+`"}
			],
			"timestamp": "2026-12-07T10:30:00Z",
			"footer": {"text": "SyncYomi 1.8.1"}
		}]
	}`)
}

type discordBody struct {
	AllowedMentions struct {
		Parse []string `json:"parse"`
	} `json:"allowed_mentions"`
	Embeds []struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Fields      []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"fields"`
		Footer struct {
			Text string `json:"text"`
		} `json:"footer"`
	} `json:"embeds"`
}

func decodeDiscord(t *testing.T, request sentRequest) discordBody {
	t.Helper()

	var body discordBody
	if err := json.Unmarshal(request.body, &body); err != nil {
		t.Fatalf("decode %q: %v", request.body, err)
	}
	if len(body.Embeds) != 1 {
		t.Fatalf("embeds: got %d, want 1", len(body.Embeds))
	}

	return body
}

func TestDiscordSender_NamesCannotPingAnyone(t *testing.T) {
	payload := successPayload()
	payload.Key = &domain.NotificationKey{Name: "@everyone"}
	payload.Summary = "Pixel 9 finished syncing to @everyone."

	request := sendTo(t, "discord", payload)

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(request.body, &raw); err != nil {
		t.Fatalf("decode %q: %v", request.body, err)
	}
	assertJSON(t, raw["allowed_mentions"], `{"parse": []}`)
}

func TestDiscordSender_ShowsNamesWithoutFormattingThem(t *testing.T) {
	payload := successPayload()
	payload.Device = &domain.NotificationDevice{Name: "my_phone_*2*"}
	payload.Summary = "my_phone_*2* finished syncing to phone."

	body := decodeDiscord(t, sendTo(t, "discord", payload))

	if got, want := body.Embeds[0].Description, `my\_phone\_\*2\* finished syncing to phone.`; got != want {
		t.Errorf("description: got %q, want %q", got, want)
	}
	if got, want := body.Embeds[0].Fields[0].Value, `my\_phone\_\*2\*`; got != want {
		t.Errorf("device field: got %q, want %q", got, want)
	}
}

func TestDiscordSender_LeavesOutFieldsWithoutAValue(t *testing.T) {
	payload := composed(domain.NotificationEventSyncSuccess, domain.NotificationPayload{
		Device: &domain.NotificationDevice{ID: "dev-1", Name: " \t ", AppName: "  ", AppVersion: " "},
		Key:    &domain.NotificationKey{Name: "   "},
	})

	body := decodeDiscord(t, sendTo(t, "discord", payload))

	if len(body.Embeds[0].Fields) != 0 {
		t.Errorf("fields: got %+v, want none for names made of spaces", body.Embeds[0].Fields)
	}
	if got, want := body.Embeds[0].Description, "A device finished syncing."; got != want {
		t.Errorf("description: got %q, want %q", got, want)
	}
}

func TestDiscordSender_NamesCannotBecomeLinksOrMentions(t *testing.T) {
	payload := composed(domain.NotificationEventSyncSuccess, domain.NotificationPayload{
		Device: &domain.NotificationDevice{Name: "https://example.com/x_y"},
		Key:    &domain.NotificationKey{Name: "<@123> `tick`"},
	})

	body := decodeDiscord(t, sendTo(t, "discord", payload))

	const device, key = "`https://example.com/x_y`", "`<@123> 'tick'`"
	if got, want := body.Embeds[0].Description, device+" finished syncing to "+key+"."; got != want {
		t.Errorf("description: got %q, want %q", got, want)
	}
	if got := body.Embeds[0].Fields[0].Value; got != device {
		t.Errorf("device field: got %q, want %q", got, device)
	}
	if got := body.Embeds[0].Fields[1].Value; got != key {
		t.Errorf("key field: got %q, want %q", got, key)
	}
}

func TestDiscordSender_KeepsTheCodeBlockClosedAroundBackticks(t *testing.T) {
	payload := failurePayload()
	payload.Failure.Detail = "before ``` after"

	body := decodeDiscord(t, sendTo(t, "discord", payload))

	details := body.Embeds[0].Fields[len(body.Embeds[0].Fields)-1].Value
	if strings.Count(details, "```") != 2 {
		t.Errorf("details %q: want exactly the opening and closing fence", details)
	}
}

func TestDiscordSender_CutsEachPartToDiscordsLimit(t *testing.T) {
	long := strings.Repeat("é", 7000)
	payload := failurePayload()
	payload.Title = long
	payload.Summary = long
	payload.Device = &domain.NotificationDevice{Name: long, AppName: long}
	payload.Key = &domain.NotificationKey{Name: long}
	payload.Failure = &domain.NotificationFailure{Cause: long, Detail: long}

	body := decodeDiscord(t, sendTo(t, "discord", payload))

	embed := body.Embeds[0]
	if got := utf8.RuneCountInString(embed.Title); got != 256 || !strings.HasSuffix(embed.Title, "…") {
		t.Errorf("title: got %d characters, want 256 ending in an ellipsis", got)
	}
	if got := utf8.RuneCountInString(embed.Description); got > 4096 || !strings.HasSuffix(embed.Description, "…") {
		t.Errorf("description: got %d characters, want at most 4096 ending in an ellipsis", got)
	}
	total := utf8.RuneCountInString(embed.Title) + utf8.RuneCountInString(embed.Description) + utf8.RuneCountInString(embed.Footer.Text)
	if len(embed.Fields) != 4 {
		t.Fatalf("fields: got %d, want 4", len(embed.Fields))
	}
	limits := map[string]int{"Device": 100, "Key": 100, "App": 1024, "Details": 1024}
	for _, field := range embed.Fields {
		length := utf8.RuneCountInString(field.Value)
		total += length + utf8.RuneCountInString(field.Name)
		if length != limits[field.Name] {
			t.Errorf("field %s: got %d characters, want %d", field.Name, length, limits[field.Name])
		}
	}
	details := embed.Fields[3].Value
	if !strings.HasPrefix(details, "```\n") || !strings.HasSuffix(details, "…\n```") {
		t.Errorf("details: want a closed code block ending in an ellipsis, got …%q", details[len(details)-12:])
	}
	if total > 6000 {
		t.Errorf("embed: got %d characters in total, want at most 6000", total)
	}
}

type telegramBody struct {
	ChatID    string `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode"`
}

func decodeTelegram(t *testing.T, request sentRequest) telegramBody {
	t.Helper()

	var body telegramBody
	if err := json.Unmarshal(request.body, &body); err != nil {
		t.Fatalf("decode %q: %v", request.body, err)
	}

	return body
}

func TestTelegramSender_LaysOutACompletedSync(t *testing.T) {
	request := sendTo(t, "telegram", successPayload())

	if request.path != "/bot123456:ABCtelegramSecretToken/sendMessage" {
		t.Errorf("path: got %q, want the sendMessage method of the bot", request.path)
	}
	assertHeader(t, request, "Content-Type", "application/json")
	assertJSON(t, request.body, `{
		"chat_id": "4242",
		"parse_mode": "HTML",
		"link_preview_options": {"is_disabled": true},
		"text": "<b>Sync completed</b>\nPixel 9 finished syncing to phone.\nDevice: Pixel 9 · Key: phone"
	}`)
}

func TestTelegramSender_LaysOutAFailedSync(t *testing.T) {
	request := sendTo(t, "telegram", failurePayload())

	assertJSON(t, request.body, `{
		"chat_id": "4242",
		"parse_mode": "HTML",
		"link_preview_options": {"is_disabled": true},
		"text": "<b>Sync failed</b>\nPixel 9 could not sync to phone.\nThe reverse proxy could not reach SyncYomi.\nDevice: Pixel 9 · Key: phone\n<code>Failed to sync: 502 Bad Gateway</code>\n<a href=\"https://sync.example.com/keys\">Open SyncYomi</a>"
	}`)
}

func TestTelegramSender_EscapesEveryPart(t *testing.T) {
	payload := failurePayload()
	payload.Title = "Sync failed for <b>&"
	payload.Summary = "<b>& could not sync to <i>."
	payload.Device = &domain.NotificationDevice{Name: "<b>&"}
	payload.Key = &domain.NotificationKey{Name: "<i>"}
	payload.Failure = &domain.NotificationFailure{Cause: "a < b & c", Detail: "</code><b>x"}
	payload.Link = "https://sync.example.com/keys?a=1&b=2"

	text := decodeTelegram(t, sendTo(t, "telegram", payload)).Text

	want := "<b>Sync failed for &lt;b&gt;&amp;</b>\n" +
		"<code>&lt;b&gt;&amp;</code> could not sync to <code>&lt;i&gt;</code>.\n" +
		"a &lt; b &amp; c\n" +
		"Device: <code>&lt;b&gt;&amp;</code> · Key: <code>&lt;i&gt;</code>\n" +
		"<code>&lt;/code&gt;&lt;b&gt;x</code>\n" +
		`<a href="https://sync.example.com/keys?a=1&amp;b=2">Open SyncYomi</a>`
	if text != want {
		t.Errorf("text:\n got %q\nwant %q", text, want)
	}
}

func composed(event domain.NotificationEvent, payload domain.NotificationPayload) domain.NotificationPayload {
	payload.Timestamp = sampleTime()

	return Options{}.prepare(event, payload)
}

func TestTelegramSender_NamesCannotBecomeMentionsOrLinks(t *testing.T) {
	payload := composed(domain.NotificationEventSyncSuccess, domain.NotificationPayload{
		Device: &domain.NotificationDevice{Name: "@someone"},
		Key:    &domain.NotificationKey{Name: "https://example.com/a?b=1&c=2"},
	})

	text := decodeTelegram(t, sendTo(t, "telegram", payload)).Text

	const device, key = "<code>@someone</code>", "<code>https://example.com/a?b=1&amp;c=2</code>"
	want := "<b>Sync completed</b>\n" +
		device + " finished syncing to " + key + ".\n" +
		"Device: " + device + " · Key: " + key
	if text != want {
		t.Errorf("text:\n got %q\nwant %q", text, want)
	}
}

func TestTelegramSender_OtherNamesCannotBecomeLinks(t *testing.T) {
	tests := []struct {
		name    string
		payload domain.NotificationPayload
		want    string
	}{
		{
			name:    "passkey",
			payload: composed(domain.NotificationEventPasskeyAdded, domain.NotificationPayload{Passkey: &domain.NotificationPasskey{Name: "t.me/joinchat"}}),
			want:    "<b>Passkey added</b>\nA passkey named <code>t.me/joinchat</code> was added for the web UI.",
		},
		{
			name: "blocked address",
			payload: composed(domain.NotificationEventLoginBlocked, domain.NotificationPayload{
				LoginBlock: &domain.NotificationLoginBlock{Address: "2001:db8::/64", Duration: 15 * time.Minute},
			}),
			want: "<b>Login blocked</b>\n<code>2001:db8::/64</code> is blocked for 15 minutes after too many failed logins.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			text := decodeTelegram(t, sendTo(t, "telegram", tc.payload)).Text

			if text != tc.want {
				t.Errorf("text:\n got %q\nwant %q", text, tc.want)
			}
		})
	}
}

func TestTelegramSender_LongNamesKeepTheMarkupWhole(t *testing.T) {
	long := strings.Repeat("@<&", 2000)
	payload := composed(domain.NotificationEventSyncFailed, domain.NotificationPayload{
		Device:  &domain.NotificationDevice{Name: long},
		Key:     &domain.NotificationKey{Name: long},
		Failure: &domain.NotificationFailure{Detail: long},
	})

	text := decodeTelegram(t, sendTo(t, "telegram", payload)).Text

	if got := len(utf16.Encode([]rune(text))); got > 4096 {
		t.Errorf("text: got %d UTF-16 units, want at most 4096", got)
	}
	if opened, closed := strings.Count(text, "<code>"), strings.Count(text, "</code>"); opened != closed || opened != 5 {
		t.Errorf("text: got %d opening and %d closing code tags, want 5 of each", opened, closed)
	}
}

func TestTelegramSender_CutsTheMessageToTelegramsLimit(t *testing.T) {
	payload := failurePayload()
	payload.Failure.Detail = strings.Repeat("<😀&", 4000)

	text := decodeTelegram(t, sendTo(t, "telegram", payload)).Text

	if got := len(utf16.Encode([]rune(text))); got > 4096 || got < 4000 {
		t.Errorf("text: got %d UTF-16 units, want it cut close to 4096", got)
	}
	if !strings.Contains(text, "…</code>\n<a href=") || !strings.HasSuffix(text, "</a>") {
		t.Errorf("text: want the detail cut with an ellipsis inside a closed tag and the link kept, got …%q", text[len(text)-80:])
	}
	if strings.Contains(text, "&…") || strings.Contains(text, "&l…") || strings.Contains(text, "&am…") {
		t.Errorf("text: an entity was cut in half near …%q", text[len(text)-80:])
	}
}

func TestNtfySender_LaysOutACompletedSync(t *testing.T) {
	request := sendTo(t, "ntfy", successPayload())

	if request.method != http.MethodPost || request.path != "/ntfy-secret-sub/my-private-topic-77" {
		t.Errorf("request: got %s %s, want a POST to the topic", request.method, request.path)
	}
	assertHeader(t, request, "X-Title", "Sync completed")
	assertHeader(t, request, "X-Priority", "2")
	assertHeader(t, request, "X-Tags", "white_check_mark")
	assertHeader(t, request, "Content-Type", "text/plain; charset=utf-8")
	if _, present := request.header["X-Click"]; present {
		t.Errorf("X-Click: got %q, want no header without a link", request.header.Get("X-Click"))
	}
	if got, want := string(request.body), "Pixel 9 finished syncing to phone."; got != want {
		t.Errorf("body: got %q, want %q", got, want)
	}
}

func TestNtfySender_LaysOutAFailedSync(t *testing.T) {
	request := sendTo(t, "ntfy", failurePayload())

	assertHeader(t, request, "X-Title", "Sync failed")
	assertHeader(t, request, "X-Priority", "4")
	assertHeader(t, request, "X-Tags", "x")
	assertHeader(t, request, "X-Click", sampleLink)
	want := "Pixel 9 could not sync to phone.\nThe reverse proxy could not reach SyncYomi.\nFailed to sync: 502 Bad Gateway"
	if got := string(request.body); got != want {
		t.Errorf("body: got %q, want %q", got, want)
	}
}

func TestNtfySender_PriorityAndTagFollowTheEvent(t *testing.T) {
	tests := []struct {
		event    domain.NotificationEvent
		priority string
		tag      string
	}{
		{domain.NotificationEventSyncStarted, "2", "arrows_counterclockwise"},
		{domain.NotificationEventSyncSuccess, "2", "white_check_mark"},
		{domain.NotificationEventSyncCancelled, "2", "warning"},
		{domain.NotificationEventSyncFailed, "4", "x"},
		{domain.NotificationEventSyncError, "4", "x"},
		{domain.NotificationEventLoginBlocked, "4", "lock"},
		{domain.NotificationEventPasswordChanged, "3", "lock"},
		{domain.NotificationEventPasskeyAdded, "3", "lock"},
		{domain.NotificationEventAppUpdateAvailable, "3", "arrow_up"},
	}

	for _, tc := range tests {
		t.Run(string(tc.event), func(t *testing.T) {
			request := sendTo(t, "ntfy", domain.NotificationPayload{Event: tc.event, Title: "Title", Summary: "Summary."})

			assertHeader(t, request, "X-Priority", tc.priority)
			assertHeader(t, request, "X-Tags", tc.tag)
		})
	}
}

func TestNtfySender_EncodesANonASCIITitle(t *testing.T) {
	payload := successPayload()
	payload.Title = "Synchronisation terminée ✓"

	request := sendTo(t, "ntfy", payload)

	raw := request.header.Get("X-Title")
	for _, r := range raw {
		if r > unicode7BitMax {
			t.Fatalf("X-Title %q: want only ASCII on the wire", raw)
		}
	}
	decoded, err := new(mime.WordDecoder).DecodeHeader(raw)
	if err != nil || decoded != payload.Title {
		t.Errorf("X-Title %q decodes to %q (%v), want %q", raw, decoded, err, payload.Title)
	}
}

const unicode7BitMax = 0x7f

func TestNtfySender_ANameCannotAddHeaders(t *testing.T) {
	const injected = "Pixel\r\nX-Priority: 5\r\nX-Injected: yes"
	payload := composed(domain.NotificationEventSyncSuccess, domain.NotificationPayload{
		Device: &domain.NotificationDevice{Name: injected},
		Key:    &domain.NotificationKey{Name: injected},
	})
	payload.Title = "Sync completed for " + injected
	payload.Link = "https://sync.example.com/keys\r\nX-Injected: yes"

	request := sendTo(t, "ntfy", payload)

	assertHeader(t, request, "X-Priority", "2")
	assertHeader(t, request, "X-Injected", "")
	for _, name := range []string{"X-Title", "X-Click"} {
		decoded, err := new(mime.WordDecoder).DecodeHeader(request.header.Get(name))
		if err != nil || strings.ContainsAny(decoded, "\r\n") {
			t.Errorf("%s decodes to %q (%v), want a single line", name, decoded, err)
		}
	}
	assertHeader(t, request, "X-Title", "Sync completed for Pixel  X-Priority: 5  X-Injected: yes")
}

func TestNtfySender_CutsTheBodyOnACharacterBoundary(t *testing.T) {
	payload := failurePayload()
	payload.Failure.Detail = strings.Repeat("é😀", 3000)

	request := sendTo(t, "ntfy", payload)

	if len(request.body) > 4096 || len(request.body) < 4080 {
		t.Errorf("body: got %d bytes, want it cut close to 4096", len(request.body))
	}
	if !utf8.Valid(request.body) || !strings.HasSuffix(string(request.body), "…") {
		t.Errorf("body: want valid UTF-8 ending in an ellipsis, got …%q", request.body[len(request.body)-12:])
	}
}

func TestWebhookSender_LaysOutACompletedSync(t *testing.T) {
	request := sendTo(t, "webhook", successPayload())

	assertHeader(t, request, "Content-Type", "application/json")
	assertHeader(t, request, "User-Agent", "SyncYomi")
	assertHeader(t, request, "Authorization", "Bearer bearerSecretToken")
	assertJSON(t, request.body, `{
		"version": 2,
		"event": "SYNC_SUCCESS",
		"subject": "Sync completed",
		"message": "Pixel 9 finished syncing to phone.",
		"timestamp": "2026-12-07T10:30:00Z",
		"protocol": "v2",
		"key": {"name": "phone"},
		"device": {"id": "dev-1", "name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"}
	}`)
}

func TestWebhookSender_LaysOutAFailedSync(t *testing.T) {
	request := sendTo(t, "webhook", failurePayload())

	assertJSON(t, request.body, `{
		"version": 2,
		"event": "SYNC_FAILED",
		"subject": "Sync failed",
		"message": "Pixel 9 could not sync to phone. The reverse proxy could not reach SyncYomi.",
		"timestamp": "2026-12-07T10:30:00Z",
		"protocol": "v2",
		"key": {"name": "phone"},
		"device": {"id": "dev-1", "name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"},
		"failure": {"cause": "The reverse proxy could not reach SyncYomi.", "detail": "Failed to sync: 502 Bad Gateway"},
		"link": "https://sync.example.com/keys"
	}`)
}

func TestWebhookSender_SendsTheOtherStructuredParts(t *testing.T) {
	tests := []struct {
		name    string
		payload domain.NotificationPayload
		want    string
	}{
		{
			name: "update",
			payload: domain.NotificationPayload{
				Event:     domain.NotificationEventAppUpdateAvailable,
				Timestamp: sampleTime(),
				Title:     "Update available",
				Summary:   "SyncYomi 1.9.0 is available. This server runs 1.8.1.",
				Update:    &domain.NotificationUpdate{CurrentVersion: "1.8.1", NewVersion: "1.9.0", ReleaseURL: "https://example.com/releases/v1.9.0"},
			},
			want: `{
				"version": 2,
				"event": "SERVER_UPDATE_AVAILABLE",
				"subject": "Update available",
				"message": "SyncYomi 1.9.0 is available. This server runs 1.8.1.",
				"timestamp": "2026-12-07T10:30:00Z",
				"update": {"current_version": "1.8.1", "new_version": "1.9.0", "release_url": "https://example.com/releases/v1.9.0"}
			}`,
		},
		{
			name: "login block",
			payload: domain.NotificationPayload{
				Event:      domain.NotificationEventLoginBlocked,
				Timestamp:  sampleTime(),
				Title:      "Login blocked",
				Summary:    "Too many failed logins from 203.0.113.7. It is blocked for 15 minutes.",
				LoginBlock: &domain.NotificationLoginBlock{Address: "203.0.113.7", Duration: 15 * time.Minute},
			},
			want: `{
				"version": 2,
				"event": "LOGIN_BLOCKED",
				"subject": "Login blocked",
				"message": "Too many failed logins from 203.0.113.7. It is blocked for 15 minutes.",
				"timestamp": "2026-12-07T10:30:00Z",
				"login_block": {"address": "203.0.113.7", "duration_seconds": 900}
			}`,
		},
		{
			name: "passkey",
			payload: domain.NotificationPayload{
				Event:     domain.NotificationEventPasskeyAdded,
				Timestamp: sampleTime(),
				Title:     "Passkey added",
				Summary:   "A passkey named Laptop was added for the web UI.",
				Passkey:   &domain.NotificationPasskey{Name: "Laptop"},
			},
			want: `{
				"version": 2,
				"event": "PASSKEY_ADDED",
				"subject": "Passkey added",
				"message": "A passkey named Laptop was added for the web UI.",
				"timestamp": "2026-12-07T10:30:00Z",
				"passkey": {"name": "Laptop"}
			}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := sendTo(t, "webhook", tc.payload)

			assertJSON(t, request.body, tc.want)
		})
	}
}

func TestNotifiarrSender_LaysOutACompletedSync(t *testing.T) {
	request := sendTo(t, "notifiarr", successPayload())

	if request.path != "/api/v1/notification/syncyomi" {
		t.Errorf("path: got %q, want the syncyomi route", request.path)
	}
	assertHeader(t, request, "X-Api-Key", "notifiarrApiKey-0123456789")
	assertJSON(t, request.body, `{
		"event": "SYNC_SUCCESS",
		"data": {
			"subject": "Sync completed",
			"message": "Pixel 9 finished syncing to phone.",
			"event": "SYNC_SUCCESS",
			"timestamp": "2026-12-07T10:30:00Z",
			"protocol": "v2",
			"key": {"name": "phone"},
			"device": {"id": "dev-1", "name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"}
		}
	}`)
}

func TestNotifiarrSender_LaysOutAFailedSync(t *testing.T) {
	request := sendTo(t, "notifiarr", failurePayload())

	assertJSON(t, request.body, `{
		"event": "SYNC_FAILED",
		"data": {
			"subject": "Sync failed",
			"message": "Pixel 9 could not sync to phone. The reverse proxy could not reach SyncYomi.",
			"event": "SYNC_FAILED",
			"timestamp": "2026-12-07T10:30:00Z",
			"protocol": "v2",
			"key": {"name": "phone"},
			"device": {"id": "dev-1", "name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"},
			"failure": {"cause": "The reverse proxy could not reach SyncYomi.", "detail": "Failed to sync: 502 Bad Gateway"},
			"link": "https://sync.example.com/keys"
		}
	}`)
}

func TestSenders_OnlyDiscordGetsMarkdown(t *testing.T) {
	payload := failurePayload()
	payload.Device = &domain.NotificationDevice{Name: "Pixel 9"}

	for _, name := range []string{"telegram", "ntfy", "webhook", "notifiarr"} {
		t.Run(name, func(t *testing.T) {
			request := sendTo(t, name, payload)

			if strings.Contains(string(request.body), "**") {
				t.Errorf("body holds bold markers that would show as asterisks:\n%s", request.body)
			}
		})
	}
}

func TestSenders_LeaveTheLinkOutWhenThereIsNone(t *testing.T) {
	payload := failurePayload()
	payload.Link = ""

	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			request := sendTo(t, fx.name, payload)

			sent := string(request.body) + request.header.Get("X-Click")
			if strings.Contains(sent, "sync.example.com") || strings.Contains(sent, "Open SyncYomi") || strings.Contains(sent, `"link"`) || strings.Contains(sent, `"url"`) {
				t.Errorf("request carries a link although none is configured:\n%s", sent)
			}
		})
	}
}

func TestSenders_VerifyTheServerCertificate(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			var requests int
			srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
			srv.Config.ErrorLog = nil
			t.Cleanup(srv.Close)
			sender := fx.build(zerolog.Nop(), srv.URL)

			err := sender.Send(t.Context(), successPayload())

			if err == nil || !strings.Contains(err.Error(), "certificate") {
				t.Errorf("Send: got %v, want a certificate error for a self-signed server", err)
			}
			if requests != 0 {
				t.Errorf("requests: got %d, want none to reach an untrusted server", requests)
			}
		})
	}
}
