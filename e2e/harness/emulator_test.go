package harness

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const fakeAdbRecovery = `case "$*" in
  *wait-for-device*) exit 0 ;;
  *get-state*) echo device; exit 0 ;;
  *"shell true"*) exit 0 ;;
esac
dir="$(dirname "$0")"
echo "$*" >> "$dir/commands"
`

func adbRefusingOnce(message string) string {
	return "#!/bin/sh\n" + fakeAdbRecovery + `if [ "$(wc -l < "$dir/commands")" -eq 1 ]; then
  echo "` + message + `" >&2
  exit 1
fi
printf 'stdin=%s' "$(cat)"
`
}

var adbReportingTheDeviceOfflineOnce = adbRefusingOnce("error: device offline")

const adbDroppingMidCommandOnce = "#!/bin/sh\n" + fakeAdbRecovery + `if [ "$(wc -l < "$dir/commands")" -eq 1 ]; then
  exit 255
fi
printf 'stdin=%s' "$(cat)"
`

const adbEchoingItsInput = "#!/bin/sh\n" + fakeAdbRecovery + `printf 'stdin=%s' "$(cat)"
`

func fakeAdb(t *testing.T, script string) (commands func() []string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "adb"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		data, _ := os.ReadFile(filepath.Join(dir, "commands"))
		if len(data) == 0 {
			return nil
		}
		return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
}

func testEmulator() *Emulator {
	return &Emulator{Serial: "emulator-5554", AVD: "syncE2E-b"}
}

func TestAdbShellStdinRetriesAfterATransportDrop(t *testing.T) {
	drops := map[string]string{
		"the device reported offline before the command ran": adbReportingTheDeviceOfflineOnce,
		"the connection dropped while the command ran":       adbDroppingMidCommandOnce,
	}
	for name, script := range drops {
		t.Run(name, func(t *testing.T) {
			commands := fakeAdb(t, script)

			out, err := testEmulator().AdbShellStdin(t.Context(), "payload", "cat > prefs.xml")

			if err != nil || out != "stdin=payload" {
				t.Fatalf("AdbShellStdin() = %q, %v, want the retried command's output with its input resent", out, err)
			}
			if got := len(commands()); got != 2 {
				t.Errorf("shell command ran %d times, want one retry", got)
			}
		})
	}
}

func TestAdbDoesNotRepeatACommandThatDroppedMidRun(t *testing.T) {
	commands := fakeAdb(t, adbDroppingMidCommandOnce)

	_, err := testEmulator().Adb(t.Context(), "shell", "am", "broadcast", "-a", "TRIGGER_SYNC")

	if err == nil {
		t.Fatal("Adb() error = nil, want the dropped command reported")
	}
	if got := commands(); len(got) != 1 || got[0] != "-s emulator-5554 shell am broadcast -a TRIGGER_SYNC" {
		t.Errorf("adb received %q, want the broadcast sent once: it may already have taken effect", got)
	}
}

func TestAdbRetriesACommandTheDeviceNeverReceived(t *testing.T) {
	refusals := []string{
		"error: device offline",
		"error: closed",
		"adb: device 'emulator-5554' not found",
	}
	for _, refusal := range refusals {
		t.Run(refusal, func(t *testing.T) {
			commands := fakeAdb(t, adbRefusingOnce(refusal))

			_, err := testEmulator().Adb(t.Context(), "shell", "am", "broadcast", "-a", "TRIGGER_SYNC")

			if err != nil || len(commands()) != 2 {
				t.Errorf("Adb() error = %v after %d runs, want it retried once and succeed", err, len(commands()))
			}
		})
	}
}

func TestAdbPassesEveryArgumentToTheCommand(t *testing.T) {
	const wantCommand = "-s emulator-5554 shell getprop sys.boot_completed"
	sent := map[string]func(*Emulator) (string, error){
		"Adb": func(e *Emulator) (string, error) { return e.Adb(t.Context(), "shell", "getprop", "sys.boot_completed") },
		"adbOnce": func(e *Emulator) (string, error) {
			return e.adbOnce(t.Context(), "shell", "getprop", "sys.boot_completed")
		},
	}
	for name, send := range sent {
		t.Run(name, func(t *testing.T) {
			commands := fakeAdb(t, adbEchoingItsInput)

			out, err := send(testEmulator())

			if err != nil || out != "stdin=" {
				t.Fatalf("%s() = %q, %v, want it to run without input", name, out, err)
			}
			if got := commands(); len(got) != 1 || got[0] != wantCommand {
				t.Errorf("adb received %q, want [%q]", got, wantCommand)
			}
		})
	}
}

func TestAdbShellStdinNamesTheCommandThatFailed(t *testing.T) {
	fakeAdb(t, "#!/bin/sh\necho 'run-as: package not debuggable' >&2\nexit 1\n")

	_, err := testEmulator().AdbShellStdin(t.Context(), "<map/>", "run-as app sh -c 'cat > shared_prefs/app.xml'")

	if err == nil || !strings.Contains(err.Error(), "cat > shared_prefs/app.xml") || !strings.Contains(err.Error(), "package not debuggable") {
		t.Errorf("AdbShellStdin() error = %v, want the command and adb's output", err)
	}
}

func TestDeviceReadsRetryAfterAMidCommandDrop(t *testing.T) {
	reads := map[string]func(*Emulator) (string, error){
		"the notification dump": func(e *Emulator) (string, error) { return e.notificationDump(t.Context()) },
		"the sync prefs":        func(e *Emulator) (string, error) { return e.ReadSyncPrefs(t.Context()) },
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			commands := fakeAdb(t, adbDroppingMidCommandOnce)

			_, err := read(testEmulator())

			if err != nil || len(commands()) != 2 {
				t.Errorf("read error = %v after %d runs, want it retried once and succeed", err, len(commands()))
			}
		})
	}
}

func TestClearLogcatEmptiesEveryDeviceLogBuffer(t *testing.T) {
	commands := fakeAdb(t, adbEchoingItsInput)

	err := testEmulator().ClearLogcat(t.Context())

	if err != nil {
		t.Fatalf("ClearLogcat() error = %v", err)
	}
	if got := commands(); len(got) != 1 || got[0] != "-s emulator-5554 logcat -b all -c" {
		t.Errorf("adb received %q, want [\"-s emulator-5554 logcat -b all -c\"]", got)
	}
}

func TestClearLogcatReportsAFailedClear(t *testing.T) {
	fakeAdb(t, "#!/bin/sh\necho 'logcat: Unable to open log device' >&2\nexit 1\n")

	err := testEmulator().ClearLogcat(t.Context())

	if err == nil {
		t.Fatal("ClearLogcat() error = nil, want the failed clear reported")
	}
}

func TestLogcatArgsCaptureTheWholeRunIntoTheLogDirWhenEnabled(t *testing.T) {
	logs := EmulatorLogs{Dir: "/artifacts", CaptureLogcat: true}

	got := logs.logcatArgs("syncE2E-a")

	want := []string{"-logcat", "*:v", "-logcat-output", "/artifacts/emulator-syncE2E-a-logcat.txt"}
	if !slices.Equal(got, want) {
		t.Errorf("logcatArgs() = %q, want %q", got, want)
	}
}

func TestLogcatArgsCaptureNothingWhenDisabled(t *testing.T) {
	logs := EmulatorLogs{Dir: "/artifacts", CaptureLogcat: false}

	got := logs.logcatArgs("syncE2E-a")

	if len(got) != 0 {
		t.Errorf("logcatArgs() = %q, want no emulator flags so no logcat is written", got)
	}
}
