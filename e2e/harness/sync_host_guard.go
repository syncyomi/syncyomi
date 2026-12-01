package harness

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
)

var syncHostPref = regexp.MustCompile(`<string name="sync_client_host"(?:\s*/>|>([^<]*)</string>)`)

func SyncHostFromPrefs(prefsXML string) string {
	match := syncHostPref.FindStringSubmatch(prefsXML)
	if match == nil {
		return ""
	}
	return html.UnescapeString(match[1])
}

func CheckSyncHost(host string, allowed []string) error {
	if host == "" {
		return errors.New("the device has no sync host")
	}
	if !slices.Contains(allowed, host) {
		return fmt.Errorf("the device's sync host is not one of the %d servers this harness started", len(allowed))
	}
	return nil
}

func CheckSyncPrefs(prefsXML string, allowed []string) error {
	if err := CheckSyncHost(SyncHostFromPrefs(prefsXML), allowed); err != nil {
		return err
	}
	if parseLongPref(prefsXML, "sync_service") != syncServiceSyncYomi {
		return errors.New("the device's sync service is not SyncYomi")
	}
	return nil
}

func (e *Emulator) RequireLocalSync(ctx context.Context, allowed ...string) error {
	prefs, err := e.ReadSyncPrefs(ctx)
	if err != nil {
		return fmt.Errorf("read sync preferences of %s: %w", e.AVD, err)
	}
	if err := CheckSyncPrefs(prefs, allowed); err != nil {
		return fmt.Errorf("%s: %w", e.AVD, err)
	}
	return nil
}
