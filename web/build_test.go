package web

import "testing"

func TestValidRouteServesEveryAppPage(t *testing.T) {
	for _, route := range []string{"keys", "logs", "notifications", "settings", "login", "onboard"} {
		if !validRoute(route) {
			t.Errorf("validRoute(%q) = false, want true so a reload serves the app", route)
		}
	}
}
