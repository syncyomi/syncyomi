package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const adbDroppingTheFirstShellCommand = `#!/bin/sh
case "$*" in
  *wait-for-device*) exit 0 ;;
  *get-state*) echo device; exit 0 ;;
  *"shell true"*) exit 0 ;;
esac
attempts="$(dirname "$0")/attempts"
echo attempt >> "$attempts"
if [ "$(wc -l < "$attempts")" -eq 1 ]; then
  echo "error: device offline" >&2
  exit 255
fi
printf 'stdin=%s' "$(cat)"
`

func fakeAdb(t *testing.T, script string) (attempts func() int) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "adb"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() int {
		data, _ := os.ReadFile(filepath.Join(dir, "attempts"))
		return strings.Count(string(data), "\n")
	}
}

func TestAdbShellStdinRetriesAfterATransportDrop(t *testing.T) {
	attempts := fakeAdb(t, adbDroppingTheFirstShellCommand)
	emulator := &Emulator{Serial: "emulator-5554", AVD: "syncE2E-b"}

	out, err := emulator.AdbShellStdin(t.Context(), "payload", "dumpsys notification --noredact")

	if err != nil || out != "stdin=payload" {
		t.Fatalf("AdbShellStdin() = %q, %v, want the retried command's output with its stdin resent", out, err)
	}
	if got := attempts(); got != 2 {
		t.Errorf("shell command ran %d times, want one retry", got)
	}
}

func TestAdbShellStdinNamesTheCommandThatFailed(t *testing.T) {
	fakeAdb(t, "#!/bin/sh\necho 'run-as: package not debuggable' >&2\nexit 1\n")
	emulator := &Emulator{Serial: "emulator-5554", AVD: "syncE2E-b"}

	_, err := emulator.AdbShellStdin(t.Context(), "", "dumpsys notification --noredact")

	if err == nil || !strings.Contains(err.Error(), "dumpsys notification") || !strings.Contains(err.Error(), "package not debuggable") {
		t.Errorf("AdbShellStdin() error = %v, want the command and adb's output", err)
	}
}
