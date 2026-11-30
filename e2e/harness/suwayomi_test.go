package harness

import "testing"

func TestSuwayomiStartupCrash(t *testing.T) {
	tests := []struct {
		name        string
		log         string
		wantCause   string
		wantCrashed bool
	}{
		{
			name:        "names the exception a crashed startup logged",
			log:         loadDump(t, "suwayomi_startup_crash.txt"),
			wantCause:   "java.lang.NoSuchMethodError: 'void android.net.Network.<init>(int)'",
			wantCrashed: true,
		},
		{
			name: "reports no crash for a server that came up",
			log:  loadDump(t, "suwayomi_startup_ready.txt"),
		},
		{
			name: "reports no crash for an empty log",
		},
		{
			name:        "reports a crash whose exception line is not written yet",
			log:         "00:10:40.190 [main] ERROR suwayomi.tachidesk.server.ServerSetup -- unhandled exception\n",
			wantCrashed: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cause, crashed := suwayomiStartupCrash(tc.log)

			if cause != tc.wantCause || crashed != tc.wantCrashed {
				t.Errorf("got cause %q crashed %v, want %q %v", cause, crashed, tc.wantCause, tc.wantCrashed)
			}
		})
	}
}
