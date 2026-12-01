package harness

import "regexp"

const redactedValue = "[redacted]"

var syncAPIKeyPref = regexp.MustCompile(`(<string name="sync_client_api_key">)[^<]+(</string>)`)

func RedactSyncAPIKey(prefsXML string) string {
	return syncAPIKeyPref.ReplaceAllString(prefsXML, "${1}"+redactedValue+"${2}")
}
