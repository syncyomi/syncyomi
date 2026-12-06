package notification

import (
	"strings"
	"testing"
)

func TestFailureCause(t *testing.T) {
	const (
		tooLarge      = "The upload was bigger than the upload size limit."
		damaged       = "The upload arrived incomplete."
		unreadable    = "The server could not read the upload."
		rejected      = "The app sent a request this server does not accept."
		blocked       = "Something in front of SyncYomi turned away the sync."
		gateway       = "The reverse proxy could not reach SyncYomi."
		serverError   = "The server ran into an error."
		outOfMemory   = "The device ran out of memory preparing the library."
		capabilities  = "The app could not ask the server what it supports."
		olderPush     = "The upload with the older sync method did not go through."
		olderDownload = "The download with the older sync method did not go through."
		redirect      = "The server address in the app redirects elsewhere."
		invalidHeader = "The API key or device name has a character that cannot be sent."
		unknown       = ""
	)

	tests := []struct {
		name   string
		detail string
		want   string
	}{
		{"upload over the limit", "The upload is larger than the server's limit. Raise syncMaxBodySizeMB on the server.", tooLarge},
		{"part over the limit", "A part of the library is still larger than the server's limit at 1024 parts. Raise syncMaxBodySizeMB on the server.", tooLarge},
		{"status 413", "Server answered 413", tooLarge},
		{"gzip header", "Failed to sync: 400 {\"message\":\"gzip: invalid header\"}\n", damaged},
		{"unexpected EOF", "Failed to sync: 400 {\"message\":\"unexpected EOF\"}\n", damaged},
		{"corrupt flate before any status code", "flate: corrupt input before offset 413", damaged},
		{"not a backup", "Failed to sync: 400 {\"message\":\"body is not a valid backup\"}\n", unreadable},
		{"missing device id", "Failed to sync: 400 {\"message\":\"missing or invalid X-Device-ID\"}\n", rejected},
		{"part without full", "Failed to sync: 400 {\"message\":\"X-Sync-Part requires X-Sync-Full: true\"}\n", rejected},
		{"status 401", "Failed to sync: 401 Unauthorized", blocked},
		{"status 403", "Failed to sync: 403 Forbidden", blocked},
		{"status 404", "Failed to sync: 404 Not Found", blocked},
		{"nginx 502 page", "Failed to sync: 502 <html>\r\n<head><title>502 Bad Gateway</title></head>\r\n<body>\r\n<center><h1>502 Bad Gateway</h1></center>\r\n<hr><center>nginx</center>\r\n</body>\r\n</html>\r\n", gateway},
		{"status 503", "Failed to sync: 503 ", gateway},
		{"status 504", "Failed to sync: 504 ", gateway},
		{"answered 502", "Server answered 502", gateway},
		{"status 520", "Failed to sync: 520 ", gateway},
		{"status 521", "Failed to sync: 521 ", gateway},
		{"status 522", "Failed to sync: 522 ", gateway},
		{"status 523", "Failed to sync: 523 ", gateway},
		{"status 524", "Failed to sync: 524 ", gateway},
		{"status 500", "Failed to sync: 500 ", serverError},
		{"out of memory error", "OutOfMemoryError", outOfMemory},
		{"not enough memory", "Not enough memory to sync this library", outOfMemory},
		{"capabilities 403", "Failed to probe server capabilities: 403", capabilities},
		{"capabilities 404", "Failed to probe server capabilities: 404", capabilities},
		{"capabilities 400", "Failed to probe server capabilities: 400", capabilities},
		{"capabilities behind a failing proxy", "Failed to probe server capabilities: 502", gateway},
		{"older push", "Failed to push sync data", olderPush},
		{"older download", "Failed to download sync data: {\"message\":\"database is locked\"}", olderDownload},
		{"redirect", "The sync server address redirects elsewhere. Enter the final address of the server in the sync settings.", redirect},
		{"invalid header", "The sync API key or the device name has a character that cannot be sent. Enter the API key again.", invalidHeader},
		{"surrounding whitespace", "  Failed to push sync data\n", olderPush},
		{"unrecognised message", "Missing X-Sync-Cursor", unknown},
		{"blank message", "  ", unknown},
		{"error page", "<html><body><h1>Error</h1><p>" + strings.Repeat("x", 400) + "</p></body></html>", unknown},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := failureCause(tc.detail)

			if got != tc.want {
				t.Errorf("failureCause(%q): got %q, want %q", tc.detail, got, tc.want)
			}
		})
	}
}
