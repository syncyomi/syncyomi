package http

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sanitizeText(t *testing.T, input string) string {
	t.Helper()

	src := filepath.Join(t.TempDir(), "syncyomi.log")
	if err := os.WriteFile(src, []byte(input), 0o600); err != nil {
		t.Fatalf("write log: %v", err)
	}

	out, err := SanitizeLogFile(src)
	if err != nil {
		t.Fatalf("SanitizeLogFile: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(out) })

	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read sanitized log: %v", err)
	}

	return string(got)
}

func TestSanitizeLogFile_RedactsSecrets(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "key=value stops at the ampersand",
			in:   `GET /api/sync?apikey=abc123&device=pixel`,
			want: `GET /api/sync?apikey=REDACTED&device=pixel`,
		},
		{
			name: "value keeps dashes and underscores",
			in:   `apikey=abc-def_ghi-123 next`,
			want: `apikey=REDACTED next`,
		},
		{
			name: "keys are case insensitive",
			in:   `ApiKey=Secret1 PASSKEY=Secret2 AuthKey=Secret3 Secret_Key=Secret4`,
			want: `ApiKey=REDACTED PASSKEY=REDACTED AuthKey=REDACTED Secret_Key=REDACTED`,
		},
		{
			name: "api_key with underscore",
			in:   `request failed api_key=abcDEF-123 retrying`,
			want: `request failed api_key=REDACTED retrying`,
		},
		{
			name: "token and password",
			in:   `token=ghp_abc.def password=hunter2!`,
			want: `token=REDACTED password=REDACTED`,
		},
		{
			name: "key colon value",
			in:   `apikey: abc-def_ghi next`,
			want: `apikey: REDACTED next`,
		},
		{
			name: "key colon value without space",
			in:   `password:hunter2 next`,
			want: `password:REDACTED next`,
		},
		{
			name: "json string value",
			in:   `{"level":"debug","apikey":"abc-def_ghi","message":"hello"}`,
			want: `{"level":"debug","apikey":"REDACTED","message":"hello"}`,
		},
		{
			name: "json value with spaces around colon",
			in:   `{"api_key" : "abc-def_ghi", "other": 1}`,
			want: `{"api_key" : "REDACTED", "other": 1}`,
		},
		{
			name: "json value containing a space stays inside the quotes",
			in:   `{"password":"two words here","message":"x"}`,
			want: `{"password":"REDACTED","message":"x"}`,
		},
		{
			name: "json nested in a log message string",
			in:   `{"level":"error","message":"bad body {\"token\":\"abc-def_ghi\",\"id\":3}"}`,
			want: `{"level":"error","message":"bad body {\"token\":\"REDACTED\",\"id\":3}"}`,
		},
		{
			name: "json unquoted value ends at the brace",
			in:   `{"token": abc123}`,
			want: `{"token": REDACTED}`,
		},
		{
			name: "value ends at the closing bracket",
			in:   `Header:map[Content-Type:[application/json] X-Api-Key:[abc-123_DEF]]`,
			want: `Header:map[Content-Type:[application/json] X-Api-Key:[REDACTED]]`,
		},
		{
			name: "quoted logfmt value keeps its spaces inside the quotes",
			in:   `msg=hello password="two words" next=1`,
			want: `msg=hello password="REDACTED" next=1`,
		},
		{
			name: "x-api-token header",
			in:   `Header:map[X-Api-Token:[abc-def_123]]`,
			want: `Header:map[X-Api-Token:[REDACTED]]`,
		},
		{
			name: "authorization header with bearer token",
			in:   `Authorization: Bearer abc.def-ghi_123 more`,
			want: `Authorization: REDACTED more`,
		},
		{
			name: "authorization header in a request dump",
			in:   `Header:map[Authorization:[Bearer abc.def-ghi_123] User-Agent:[SyncYomi]]`,
			want: `Header:map[Authorization:[REDACTED] User-Agent:[SyncYomi]]`,
		},
		{
			name: "authorization basic",
			in:   `authorization=Basic dXNlcjpwYXNz`,
			want: `authorization=REDACTED`,
		},
		{
			name: "bearer token on its own",
			in:   `sent header Bearer abc.def-ghi_123 to host`,
			want: `sent header Bearer REDACTED to host`,
		},
		{
			name: "bearer is case insensitive",
			in:   `got BEARER abc123`,
			want: `got BEARER REDACTED`,
		},
		{
			name: "telegram bot token in a url error",
			in:   `{"level":"error","sender":"telegram","error":"Post \"https://api.telegram.org/bot123456:ABC-def_GHI/sendMessage\": dial tcp 149.154.167.220:443: i/o timeout","message":"telegram client request error: SYNC_SUCCESS"}`,
			want: `{"level":"error","sender":"telegram","error":"Post \"https://api.telegram.org/botREDACTED/sendMessage\": dial tcp 149.154.167.220:443: i/o timeout","message":"telegram client request error: SYNC_SUCCESS"}`,
		},
		{
			name: "telegram bot token in a request dump",
			in:   `could not make request: &{Method:POST URL:https://api.telegram.org/bot123456:ABC-def_GHI/sendMessage Proto:HTTP/1.1`,
			want: `could not make request: &{Method:POST URL:https://api.telegram.org/botREDACTED/sendMessage Proto:HTTP/1.1`,
		},
		{
			name: "discord webhook id and token",
			in:   `{"error":"Post \"https://discord.com/api/webhooks/1122334455667788/aB3-cD_eF9gH\": EOF"}`,
			want: `{"error":"Post \"https://discord.com/api/webhooks/REDACTED/REDACTED\": EOF"}`,
		},
		{
			name: "discordapp webhook",
			in:   `URL:https://discordapp.com/api/webhooks/1122334455667788/aB3-cD_eF9gH Proto:HTTP/1.1`,
			want: `URL:https://discordapp.com/api/webhooks/REDACTED/REDACTED Proto:HTTP/1.1`,
		},
		{
			name: "discord versioned webhook with query",
			in:   `https://discord.com/api/v10/webhooks/1122334455667788/aB3-cD_eF9gH?wait=true`,
			want: `https://discord.com/api/v10/webhooks/REDACTED/REDACTED?wait=true`,
		},
		{
			name: "webhook url in an old request error",
			in:   `could not make request to https://hooks.example.com/services/T000/B000/abcDEF: Post "https://hooks.example.com/services/T000/B000/abcDEF": EOF`,
			want: `could not make request to https://hooks.example.com/REDACTED: Post "https://hooks.example.com/REDACTED": EOF`,
		},
		{
			name: "ntfy topic url in an old request error",
			in:   `{"error":"Post \"https://ntfy.example.org:8443/my-private-topic\": dial tcp: lookup ntfy.example.org: no such host"}`,
			want: `{"error":"Post \"https://ntfy.example.org:8443/REDACTED\": dial tcp: lookup ntfy.example.org: no such host"}`,
		},
		{
			name: "credentials inside a url",
			in:   `could not reach https://admin:s3cret@hooks.example.com/x`,
			want: `could not reach https://REDACTED@hooks.example.com/x`,
		},
		{
			name: "sync admin api key in a json access line",
			in:   `{"level":"trace","type":"access","time":"2026-12-06T10:00:00Z","remote_ip":"10.0.0.5:51234","url":"/api/sync/admin/AbCdEf123456_-xyz/status","proto":"HTTP/1.1","method":"GET","user_agent":"Mozilla/5.0","status":200,"latency_ms":1.2,"bytes_in":0,"bytes_out":88,"message":"incoming_request"}`,
			want: `{"level":"trace","type":"access","time":"2026-12-06T10:00:00Z","remote_ip":"10.0.0.5:51234","url":"/api/sync/admin/REDACTED/status","proto":"HTTP/1.1","method":"GET","user_agent":"Mozilla/5.0","status":200,"latency_ms":1.2,"bytes_in":0,"bytes_out":88,"message":"incoming_request"}`,
		},
		{
			name: "sync admin api key in a console access line",
			in:   `2026-12-06T10:00:00Z TRC incoming_request bytes_in=0 method=GET status=200 type=access url=/api/sync/admin/AbCdEf123456_-xyz/history/3/download`,
			want: `2026-12-06T10:00:00Z TRC incoming_request bytes_in=0 method=GET status=200 type=access url=/api/sync/admin/REDACTED/history/3/download`,
		},
		{
			name: "sync admin api key at the end of the path",
			in:   `url=/api/sync/admin/AbCdEf123456 status=404`,
			want: `url=/api/sync/admin/REDACTED status=404`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeText(t, tt.in+"\n")

			if got != tt.want+"\n" {
				t.Errorf("got  %q\nwant %q", got, tt.want+"\n")
			}
		})
	}
}

func TestSanitizeLogFile_LeavesOtherLinesUnchanged(t *testing.T) {
	lines := []string{
		`{"level":"info","time":"2026-12-06T10:00:00Z","message":"sync completed for device pixel-7"}`,
		`{"level":"info","time":"2026-12-06T10:00:01Z","message":"password changed for the web UI"}`,
		`{"level":"info","time":"2026-12-06T10:00:02Z","message":"passkey added: Laptop"}`,
		`{"level":"warn","time":"2026-12-06T10:00:03Z","message":"login blocked for 203.0.113.7"}`,
		`{"level":"debug","time":"2026-12-06T10:00:04Z","message":"token refresh scheduled in 5m"}`,
		`2026-12-06T10:00:05Z TRC incoming_request bytes_in=0 method=GET status=200 type=access url=/api/sync/status`,
		`2026-12-06T10:00:06Z DBG sending notification for SYNC_SUCCESS sender=telegram name=tg`,
		`{"level":"error","sender":"telegram","status":500,"response":"chat not found","message":"bad status"}`,
		`GET /api/sync?apikey=&device=pixel`,
		`token_count=5 tokens=3 keyboard=us authorized=true author=bob`,
		`url=/api/sync/admin url=/api/sync/admin/ url=/api/keys`,
		`could not make request to hooks.example.com: dial tcp 192.0.2.1:443: connect: connection refused`,
		`https://example.com/docs/api https://api.telegram.org/getMe`,
		``,
	}

	for _, line := range lines {
		t.Run(line, func(t *testing.T) {
			got := sanitizeText(t, line+"\n")

			if got != line+"\n" {
				t.Errorf("got  %q\nwant %q", got, line+"\n")
			}
		})
	}
}

func TestSanitizeLogFile_KeepsLineStructure(t *testing.T) {
	in := "first apikey=abc123\r\nsecond line\n\nlast line apikey=zzz999"
	want := "first apikey=REDACTED\r\nsecond line\n\nlast line apikey=REDACTED"

	got := sanitizeText(t, in)

	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestSanitizeLogFile_RedactsEveryLineOfALargeFile(t *testing.T) {
	var in, want strings.Builder
	for range 20000 {
		in.WriteString("level=info apikey=abc-def_123 message=hello\n")
		want.WriteString("level=info apikey=REDACTED message=hello\n")
	}

	got := sanitizeText(t, in.String())

	if got != want.String() {
		t.Errorf("sanitised output differs from expected (got %d bytes, want %d)", len(got), want.Len())
	}
}

func TestSanitizeLogFile_MissingFile(t *testing.T) {
	_, err := SanitizeLogFile(filepath.Join(t.TempDir(), "missing.log"))

	if err == nil {
		t.Fatal("SanitizeLogFile: got nil error for a missing file")
	}
}
