package harness

import (
	"fmt"
	"os"
	"strconv"
)

const (
	EmulatorPortAEnv = "E2E_EMULATOR_PORT_A"
	EmulatorPortBEnv = "E2E_EMULATOR_PORT_B"

	DefaultEmulatorPortA = 5554
	DefaultEmulatorPortB = 5556

	minEmulatorPort = 5554
	maxEmulatorPort = 5682
)

func EmulatorPorts() (a, b int, err error) {
	a, err = emulatorPortFromEnv(EmulatorPortAEnv, DefaultEmulatorPortA)
	if err != nil {
		return 0, 0, err
	}
	b, err = emulatorPortFromEnv(EmulatorPortBEnv, DefaultEmulatorPortB)
	if err != nil {
		return 0, 0, err
	}
	if a == b {
		return 0, 0, fmt.Errorf("%s and %s are both %d, the two emulators need different ports", EmulatorPortAEnv, EmulatorPortBEnv, a)
	}
	return a, b, nil
}

func emulatorPortFromEnv(name string, fallback int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < minEmulatorPort || port > maxEmulatorPort || port%2 != 0 {
		return 0, fmt.Errorf("%s=%q: want an even emulator console port between %d and %d", name, raw, minEmulatorPort, maxEmulatorPort)
	}
	return port, nil
}
