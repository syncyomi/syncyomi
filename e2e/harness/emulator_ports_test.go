package harness

import (
	"strings"
	"testing"
)

func TestEmulatorPorts(t *testing.T) {
	tests := []struct {
		name    string
		a, b    string
		wantA   int
		wantB   int
		wantErr string
	}{
		{name: "defaults when unset", wantA: 5554, wantB: 5556},
		{name: "overrides both", a: "5560", b: "5562", wantA: 5560, wantB: 5562},
		{name: "overrides one", b: "5600", wantA: 5554, wantB: 5600},
		{name: "accepts the upper bound", a: "5682", wantA: 5682, wantB: 5556},
		{name: "rejects an odd port", a: "5561", wantErr: "E2E_EMULATOR_PORT_A"},
		{name: "rejects a port below the console range", b: "5552", wantErr: "E2E_EMULATOR_PORT_B"},
		{name: "rejects a port above the console range", a: "5684", wantErr: "E2E_EMULATOR_PORT_A"},
		{name: "rejects text", a: "five", wantErr: "E2E_EMULATOR_PORT_A"},
		{name: "rejects the same port twice", a: "5560", b: "5560", wantErr: "different ports"},
		{name: "rejects an override that collides with the other default", a: "5556", wantErr: "different ports"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(EmulatorPortAEnv, tt.a)
			t.Setenv(EmulatorPortBEnv, tt.b)

			a, b, err := EmulatorPorts()

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to mention %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if a != tt.wantA || b != tt.wantB {
				t.Errorf("ports = %d, %d, want %d, %d", a, b, tt.wantA, tt.wantB)
			}
		})
	}
}
