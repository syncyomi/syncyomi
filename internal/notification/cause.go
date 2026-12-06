package notification

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

const (
	causeTooLarge      = "The upload was bigger than the upload size limit."
	causeDamaged       = "The upload arrived incomplete."
	causeUnreadable    = "The server could not read the upload."
	causeRejected      = "The app sent a request this server does not accept."
	causeBlocked       = "Something in front of SyncYomi turned away the sync."
	causeGateway       = "The reverse proxy could not reach SyncYomi."
	causeServerError   = "The server ran into an error."
	causeOutOfMemory   = "The device ran out of memory preparing the library."
	causeCapabilities  = "The app could not ask the server what it supports."
	causeOlderPush     = "The upload with the older sync method did not go through."
	causeOlderDownload = "The download with the older sync method did not go through."
	causeRedirect      = "The server address in the app redirects elsewhere."
	causeInvalidHeader = "The API key or device name has a character that cannot be sent."
)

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
	firstServerError      = 500
)

var (
	damagedUploadPattern    = regexp.MustCompile(`(?i)gzip: invalid header|unexpected EOF|flate: corrupt input`)
	capabilitiesPattern     = regexp.MustCompile(`^Failed to probe server capabilities: (\d{3})`)
	serverAnswerPattern     = regexp.MustCompile(`(?s)(?:Failed to sync:|Server answered|\bHTTP) (\d{3})\b\s*(.*)$`)
	unreadableBackupPattern = regexp.MustCompile(`(?i)not a valid backup`)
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

func failureCause(detail string) string {
	reported := strings.TrimSpace(detail)

	if damagedUploadPattern.MatchString(reported) {
		return causeDamaged
	}

	switch {
	case strings.HasPrefix(reported, reportedPayloadTooLarge), strings.HasPrefix(reported, reportedPartsTooLarge):
		return causeTooLarge
	case strings.HasPrefix(reported, reportedRedirect):
		return causeRedirect
	case strings.HasPrefix(reported, reportedInvalidHeader):
		return causeInvalidHeader
	case reported == reportedOutOfMemory, reported == reportedNotEnoughMemory:
		return causeOutOfMemory
	case reported == reportedOlderPush:
		return causeOlderPush
	case strings.HasPrefix(reported, reportedOlderDownload):
		return causeOlderDownload
	}

	if probe := capabilitiesPattern.FindStringSubmatch(reported); probe != nil {
		if isGatewayStatus(statusCode(probe[1])) {
			return causeGateway
		}

		return causeCapabilities
	}

	if answer := serverAnswerPattern.FindStringSubmatch(reported); answer != nil {
		return answerCause(statusCode(answer[1]), answer[2])
	}

	return ""
}

func answerCause(code int, body string) string {
	switch {
	case code == statusPayloadTooLarge:
		return causeTooLarge
	case isGatewayStatus(code):
		return causeGateway
	case code >= firstServerError:
		return causeServerError
	case isBlockedStatus(code):
		return causeBlocked
	case unreadableBackupPattern.MatchString(serverWords(body)):
		return causeUnreadable
	}

	return causeRejected
}

func serverWords(body string) string {
	var answer struct {
		Message *string `json:"message"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(body)), &answer); err == nil && answer.Message != nil {
		return *answer.Message
	}

	return body
}

func statusCode(digits string) int {
	code, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}

	return code
}
