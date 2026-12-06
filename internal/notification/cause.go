package notification

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

type failureKindName string

const (
	kindTooLarge      failureKindName = "too-large"
	kindDamaged       failureKindName = "damaged-upload"
	kindUnreadable    failureKindName = "unreadable-backup"
	kindRejected      failureKindName = "rejected-request"
	kindBlocked       failureKindName = "blocked"
	kindGateway       failureKindName = "gateway"
	kindServerError   failureKindName = "server-error"
	kindOutOfMemory   failureKindName = "out-of-memory"
	kindCapabilities  failureKindName = "capabilities"
	kindOlderPush     failureKindName = "older-push"
	kindOlderDownload failureKindName = "older-download"
	kindRedirect      failureKindName = "redirect"
	kindInvalidHeader failureKindName = "invalid-header"
	kindUnknown       failureKindName = "unknown"
)

func failureCause(detail string) string {
	switch failureKind(detail) {
	case kindTooLarge:
		return "The upload was bigger than the upload size limit."
	case kindDamaged:
		return "The upload arrived incomplete."
	case kindUnreadable:
		return "The server could not read the upload."
	case kindRejected:
		return "The app sent a request this server does not accept."
	case kindBlocked:
		return "A proxy or firewall turned the sync away."
	case kindGateway:
		return "The reverse proxy could not reach SyncYomi."
	case kindServerError:
		return "The server ran into an error."
	case kindOutOfMemory:
		return "The device ran out of memory preparing the library."
	case kindCapabilities:
		return "The app could not ask the server what it supports."
	case kindOlderPush:
		return "The upload with the older sync method did not go through."
	case kindOlderDownload:
		return "The download with the older sync method did not go through."
	case kindRedirect:
		return "The server address in the app redirects elsewhere."
	case kindInvalidHeader:
		return "The API key or device name has a character that cannot be sent."
	}

	return ""
}

const (
	reportedPayloadTooLarge = "The upload is larger than the server's limit."
	reportedPartsTooLarge   = "A part of the library is still larger than the server's limit at 1024 parts."
	reportedRedirect        = "The sync server address redirects elsewhere."
	reportedInvalidHeader   = "The sync API key or the device name has a character that cannot be sent."
	reportedOutOfMemory     = "OutOfMemoryError"
	reportedNotEnoughMemory = "Not enough memory to sync this library"
	reportedOlderPush       = "Failed to push sync data"
	reportedOlderDownload   = "Failed to download sync data:"

	statusPayloadTooLarge = 413
	maxQuotedLength       = 120
	firstServerError      = 500
)

var (
	damagedUploadPattern    = regexp.MustCompile(`(?i)gzip: invalid header|unexpected EOF|flate: corrupt input`)
	capabilitiesPattern     = regexp.MustCompile(`^Failed to probe server capabilities: (\d{3})`)
	serverAnswerPattern     = regexp.MustCompile(`(?s)(?:Failed to sync:|Server answered|\bHTTP) (\d{3})\b\s*(.*)$`)
	unreadableBackupPattern = regexp.MustCompile(`(?i)not a valid backup`)
	markupPattern           = regexp.MustCompile(`<[^>]*>`)
)

func isGatewayStatus(code int) bool {
	switch code {
	case 502, 503, 504, 520, 521, 522, 523, 524:
		return true
	}

	return false
}

func isBlockedStatus(code int) bool {
	return code == 401 || code == 403 || code == 404
}

func failureKind(detail string) failureKindName {
	reported := strings.TrimSpace(detail)

	if damagedUploadPattern.MatchString(reported) {
		return kindDamaged
	}

	switch {
	case strings.HasPrefix(reported, reportedPayloadTooLarge), strings.HasPrefix(reported, reportedPartsTooLarge):
		return kindTooLarge
	case strings.HasPrefix(reported, reportedRedirect):
		return kindRedirect
	case strings.HasPrefix(reported, reportedInvalidHeader):
		return kindInvalidHeader
	case reported == reportedOutOfMemory, reported == reportedNotEnoughMemory:
		return kindOutOfMemory
	case reported == reportedOlderPush:
		return kindOlderPush
	case strings.HasPrefix(reported, reportedOlderDownload):
		return kindOlderDownload
	}

	if probe := capabilitiesPattern.FindStringSubmatch(reported); probe != nil {
		if isGatewayStatus(statusCode(probe[1])) {
			return kindGateway
		}

		return kindCapabilities
	}

	if answer := serverAnswerPattern.FindStringSubmatch(reported); answer != nil {
		return answerKind(statusCode(answer[1]), answer[2])
	}

	return kindUnknown
}

func answerKind(code int, body string) failureKindName {
	switch {
	case code == statusPayloadTooLarge:
		return kindTooLarge
	case isGatewayStatus(code):
		return kindGateway
	case code >= firstServerError:
		return kindServerError
	case isBlockedStatus(code):
		return kindBlocked
	case unreadableBackupPattern.MatchString(serverWords(body)):
		return kindUnreadable
	}

	return kindRejected
}

func serverWords(body string) string {
	var answer struct {
		Message *string `json:"message"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(body)), &answer); err == nil && answer.Message != nil {
		return shortened(*answer.Message)
	}

	return shortened(strings.Join(strings.Fields(markupPattern.ReplaceAllString(body, " ")), " "))
}

// shortened cuts like the web UI's JavaScript does, which counts UTF-16 code units.
func shortened(text string) string {
	units := utf16.Encode([]rune(text))
	if len(units) <= maxQuotedLength {
		return text
	}

	return strings.TrimRightFunc(string(utf16.Decode(units[:maxQuotedLength-1])), unicode.IsSpace) + ellipsis
}

func statusCode(digits string) int {
	code, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}

	return code
}
