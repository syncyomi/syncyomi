package harness

import (
	"slices"
	"strings"
	"testing"
)

func TestConfigTOML_ListensOnLoopbackOnly(t *testing.T) {
	got := configTOML(8790)

	if !strings.Contains(got, `host = "127.0.0.1"`) {
		t.Errorf("config does not bind the loopback address:\n%s", got)
	}
	if strings.Contains(got, "0.0.0.0") {
		t.Errorf("config binds every interface:\n%s", got)
	}
}

func TestSuwayomiProps_ListensOnLoopbackOnly(t *testing.T) {
	props := suwayomiProps("/tmp/root", &SyncServer{BaseURL: "http://127.0.0.1:8790", APIKey: "k"})

	if !slices.Contains(props, "-Dsuwayomi.tachidesk.config.server.ip=127.0.0.1") {
		t.Errorf("suwayomi is not bound to the loopback address: %v", props)
	}
}
