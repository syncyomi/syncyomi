package notification

import (
	"cmp"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/pkg/errors"
	"github.com/rs/zerolog"
)

const (
	maxResponseRead    = 4096
	maxResponseSummary = 200
	minSecretLength    = 4
	redactedMarker     = "[redacted]"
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

	for segment := range strings.SplitSeq(parsed.Path, "/") {
		secrets = append(secrets, segment)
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
	cause := transportCause(err)
	if cause == nil {
		cause = errors.New("%s", d.scrub.Replace(err.Error()))
	}

	event := d.log.Error().Err(cause)
	if host == "" {
		event.Msg(action)
		return errors.Wrap(cause, "%s", action)
	}

	event.Str("host", host).Msg(action)

	return errors.Wrap(cause, "%s to %s", action, host)
}

func (d delivery) summarize(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, maxResponseRead))

	text := strings.ToValidUTF8(string(raw), "")
	text = strings.Join(strings.Fields(d.scrub.Replace(text)), " ")

	if utf8.RuneCountInString(text) > maxResponseSummary {
		text = string([]rune(text)[:maxResponseSummary]) + "..."
	}

	return text
}

func (d delivery) response(res *http.Response) string {
	summary := d.summarize(res.Body)

	d.log.Trace().Int("status", res.StatusCode).Str("response", summary).Msg("response received")

	return summary
}

func (d delivery) badStatus(res *http.Response, summary string) error {
	d.log.Error().Int("status", res.StatusCode).Str("response", summary).Msg("bad status")

	if summary == "" {
		return errors.New("bad status: %d", res.StatusCode)
	}

	return errors.New("bad status: %d response: %s", res.StatusCode, summary)
}
