package notification

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/pkg/errors"
	"github.com/rs/zerolog"
)

const (
	maxResponseRead    = 4096
	maxResponseDrain   = 65536
	longSegmentLength  = 16
	maxResponseSummary = 200
	minSecretLength    = 4
	redactedMarker     = "[redacted]"
	sendTimeout        = 30 * time.Second
	maxRetryWait       = 30 * time.Second
	defaultRetryWait   = time.Second
)

type delivery struct {
	log   zerolog.Logger
	scrub *strings.Replacer
}

func newDelivery(log zerolog.Logger, event domain.NotificationEvent, secrets ...string) delivery {
	return delivery{
		log:   log.With().Str("event", string(event)).Logger(),
		scrub: newScrubber(secrets),
	}
}

func newScrubber(secrets []string) *strings.Replacer {
	seen := map[string]struct{}{}
	var variants []string

	for _, secret := range secrets {
		for _, v := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
			if len(v) < minSecretLength {
				continue
			}
			if _, ok := seen[v]; ok {
				continue
			}
			seen[v] = struct{}{}
			variants = append(variants, v)
		}
	}

	slices.SortFunc(variants, func(a, b string) int { return cmp.Compare(len(b), len(a)) })

	pairs := make([]string, 0, len(variants)*2)
	for _, v := range variants {
		pairs = append(pairs, v, redactedMarker)
	}

	return strings.NewReplacer(pairs...)
}

func urlSecrets(raw string) []string {
	secrets := []string{raw}

	parsed, err := url.Parse(raw)
	if err != nil {
		return secrets
	}

	secrets = append(secrets, parsed.Path, parsed.EscapedPath(), strings.Trim(parsed.Path, "/"), parsed.RawQuery)

	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	for i, segment := range segments {
		if i == len(segments)-1 || looksLikeSecret(segment) {
			secrets = append(secrets, segment)
		}
	}

	for _, values := range parsed.Query() {
		secrets = append(secrets, values...)
	}

	if parsed.User != nil {
		secrets = append(secrets, parsed.User.String())
		if password, ok := parsed.User.Password(); ok {
			secrets = append(secrets, password)
		}
	}

	return secrets
}

func looksLikeSecret(segment string) bool {
	return len(segment) >= longSegmentLength || strings.ContainsFunc(segment, unicode.IsDigit)
}

func tokenSecrets(token string) []string {
	secrets := []string{token}
	if _, after, found := strings.Cut(token, ":"); found {
		secrets = append(secrets, after)
	}

	return secrets
}

type scrubbedError struct {
	text  string
	cause error
}

func (e *scrubbedError) Error() string { return e.text }

func (e *scrubbedError) Unwrap() error { return e.cause }

func transportCause(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return nil
	}

	cause := urlErr.Err
	for errors.As(cause, &urlErr) {
		cause = urlErr.Err
	}

	return cause
}

func (d delivery) fail(action string, err error, host string) error {
	cause := err
	if inner := transportCause(err); inner != nil {
		cause = inner
	}

	scrubbed := &scrubbedError{text: d.scrub.Replace(cause.Error()), cause: cause}

	event := d.log.Warn().Err(scrubbed)
	if host == "" {
		event.Msg(action)
		return errors.Wrap(scrubbed, "%s", action)
	}

	event.Str("host", host).Msg(action)

	return errors.Wrap(scrubbed, "%s to %s", action, host)
}

func (d delivery) invalidAddress() error {
	d.log.Warn().Msg("request address is not a valid URL")

	return errors.New("could not create request: the address is not a valid URL")
}

func readResponse(body io.Reader) []byte {
	raw, _ := io.ReadAll(io.LimitReader(body, maxResponseRead))
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxResponseDrain))

	return raw
}

func (d delivery) summarize(raw []byte) string {
	text := strings.ToValidUTF8(string(raw), "")
	text = strings.Map(dropControl, d.scrub.Replace(text))
	text = strings.Join(strings.Fields(text), " ")

	if utf8.RuneCountInString(text) > maxResponseSummary {
		text = string([]rune(text)[:maxResponseSummary]) + "..."
	}

	return text
}

func dropControl(r rune) rune {
	if unicode.IsControl(r) && !unicode.IsSpace(r) {
		return -1
	}

	return r
}

func (d delivery) badStatus(status int, summary string) error {
	message := "bad status"
	if status == http.StatusTooManyRequests {
		message = "rate limited again, giving up"
	}
	d.log.Warn().Int("status", status).Str("response", summary).Msg(message)

	if summary == "" {
		return errors.New("bad status: %d", status)
	}

	return errors.New("bad status: %d response: %s", status, summary)
}

type poster struct {
	client *http.Client
	pause  func(time.Duration)
}

func newPoster() poster {
	return poster{client: &http.Client{Timeout: sendTimeout}, pause: time.Sleep}
}

type outgoing struct {
	url       string
	headers   map[string]string
	body      []byte
	delivered func(status int) bool
}

func anySuccess(status int) bool {
	return status >= 200 && status < 300
}

func onlyOK(status int) bool {
	return status == http.StatusOK
}

func (p poster) post(d delivery, out outgoing) error {
	status, header, raw, err := p.attempt(d, out)
	if err != nil {
		return err
	}

	if status == http.StatusTooManyRequests {
		wait := retryWait(header, raw)
		d.log.Warn().Int("status", status).Dur("wait", wait).Msg("rate limited, trying once more")
		p.pause(wait)

		status, _, raw, err = p.attempt(d, out)
		if err != nil {
			return err
		}
	}

	if !out.delivered(status) {
		return d.badStatus(status, d.summarize(raw))
	}

	d.log.Debug().Msg("notification sent")

	return nil
}

func (p poster) attempt(d delivery, out outgoing) (int, http.Header, []byte, error) {
	req, err := http.NewRequest(http.MethodPost, out.url, bytes.NewReader(out.body))
	if err != nil {
		return 0, nil, nil, d.invalidAddress()
	}
	for name, value := range out.headers {
		req.Header.Set(name, value)
	}

	res, err := p.client.Do(req)
	if err != nil {
		return 0, nil, nil, d.fail("could not make request", err, req.URL.Host)
	}
	defer res.Body.Close()

	raw := readResponse(res.Body)
	d.log.Trace().Int("status", res.StatusCode).Str("response", d.summarize(raw)).Msg("response received")

	return res.StatusCode, res.Header, raw, nil
}

func retryWait(header http.Header, body []byte) time.Duration {
	seconds, found := headerRetrySeconds(header.Get("Retry-After"))
	if !found {
		seconds, found = bodyRetrySeconds(body)
	}

	switch {
	case !found || seconds <= 0:
		return defaultRetryWait
	case seconds >= maxRetryWait.Seconds():
		return maxRetryWait
	}

	return time.Duration(seconds * float64(time.Second))
}

func headerRetrySeconds(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.ParseFloat(value, 64); err == nil {
		return seconds, true
	}
	if at, err := http.ParseTime(value); err == nil {
		return time.Until(at).Seconds(), true
	}

	return 0, false
}

// bodyRetrySeconds reads the wait Discord puts in "retry_after" and Telegram in "parameters.retry_after", both in seconds.
func bodyRetrySeconds(body []byte) (float64, bool) {
	var answer struct {
		RetryAfter *float64 `json:"retry_after"`
		Parameters struct {
			RetryAfter *float64 `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return 0, false
	}

	switch {
	case answer.RetryAfter != nil:
		return *answer.RetryAfter, true
	case answer.Parameters.RetryAfter != nil:
		return *answer.Parameters.RetryAfter, true
	}

	return 0, false
}
