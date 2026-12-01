package harness

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	AppPackage  = "eu.kanade.tachiyomi.sy.debug"
	prefsFile   = AppPackage + "_preferences.xml"
	mainAct     = AppPackage + "/eu.kanade.tachiyomi.ui.main.MainActivity"
	deviceDBDir = "databases"

	syncServiceOff      = 0
	syncServiceSyncYomi = 1
)

type SyncPrefs struct {
	Host   string
	APIKey string
}

func (p SyncPrefs) service() int {
	if p.Host == "" {
		return syncServiceOff
	}
	return syncServiceSyncYomi
}

func prefsXML(p SyncPrefs) string {
	return fmt.Sprintf(`<?xml version='1.0' encoding='utf-8' standalone='yes' ?>
<map>
    <string name="sync_client_host">%s</string>
    <string name="sync_client_api_key">%s</string>
    <int name="sync_service" value="%d" />
    <boolean name="__APP_STATE_onboarding_complete" value="true" />
    <boolean name="eh_debug_toggle_enable_debug_overlay" value="false" />
    <boolean name="appSettings" value="false" />
    <boolean name="extensionRepoSettings" value="false" />
    <boolean name="sourceSettings" value="false" />
    <boolean name="privateSettings" value="false" />
</map>
`, p.Host, p.APIKey, p.service())
}

func (e *Emulator) InstallApp(ctx context.Context, apkPath string) error {
	_, err := e.Adb(ctx, "install", "-r", "-g", apkPath)
	return err
}

func (e *Emulator) ResetApp(ctx context.Context, p SyncPrefs) error {
	if out, err := e.Adb(ctx, "shell", "pm", "clear", AppPackage); err != nil || !strings.Contains(out, "Success") {
		return fmt.Errorf("pm clear: %v %s", err, out)
	}
	if err := e.WriteSyncPrefs(ctx, p); err != nil {
		return err
	}
	_, _ = e.Adb(ctx, "shell", "pm", "grant", AppPackage, "android.permission.POST_NOTIFICATIONS")
	_, _ = e.Adb(ctx, "shell", "appops", "set", AppPackage, "MANAGE_EXTERNAL_STORAGE", "allow")
	return nil
}

func (e *Emulator) WriteSyncPrefs(ctx context.Context, p SyncPrefs) error {
	if err := e.ForceStopApp(ctx); err != nil {
		return err
	}
	script := fmt.Sprintf(`run-as %s sh -c 'mkdir -p shared_prefs && cat > shared_prefs/%s'`, AppPackage, prefsFile)
	if _, err := e.AdbShellStdin(ctx, prefsXML(p), script); err != nil {
		return fmt.Errorf("write prefs: %w", err)
	}
	return nil
}

func (e *Emulator) AdbShellStdin(ctx context.Context, stdin, command string) (string, error) {
	return e.adbRepeatable(ctx, []byte(stdin), "shell", command)
}

func (e *Emulator) LaunchApp(ctx context.Context) error {
	if _, err := e.Adb(ctx, "shell", "am", "start", "-n", mainAct); err != nil {
		return err
	}
	time.Sleep(3 * time.Second)
	return nil
}

func (e *Emulator) ForceStopApp(ctx context.Context) error {
	_, err := e.Adb(ctx, "shell", "am", "force-stop", AppPackage)
	return err
}

func (e *Emulator) TriggerSyncBroadcast(ctx context.Context) error {
	out, err := e.Adb(ctx, "shell", "am", "broadcast",
		"-a", AppPackage+".TRIGGER_SYNC", "-p", AppPackage)
	if err != nil {
		return err
	}
	if !strings.Contains(out, "Broadcast completed") {
		return fmt.Errorf("broadcast not delivered: %s", out)
	}
	return nil
}

// PushBackup stages the file in the app's own cache, since scoped storage denies the app a file:// path
// on shared storage.
func (e *Emulator) PushBackup(ctx context.Context, localPath string) (string, error) {
	name := filepath.Base(localPath)
	staged := "/data/local/tmp/" + name
	if _, err := e.Adb(ctx, "push", localPath, staged); err != nil {
		return "", err
	}
	if _, err := e.Adb(ctx, "shell", "run-as", AppPackage, "sh", "-c", fmt.Sprintf("'mkdir -p cache && cat %s > cache/%s'", staged, name)); err != nil {
		return "", err
	}
	return "/data/user/0/" + AppPackage + "/cache/" + name, nil
}

func (e *Emulator) DeleteStagedBackup(ctx context.Context, localPath string) error {
	name := filepath.Base(localPath)
	if _, err := e.Adb(ctx, "shell", "rm", "-f", "/data/local/tmp/"+name); err != nil {
		return err
	}
	_, err := e.Adb(ctx, "shell", "run-as", AppPackage, "rm", "-f", "cache/"+name)
	return err
}

func (e *Emulator) ClearLogcat(ctx context.Context) error {
	_, err := e.Adb(ctx, "logcat", "-b", "all", "-c")
	return err
}

func (e *Emulator) OpenBackupFile(ctx context.Context, devicePath string) error {
	out, err := e.Adb(ctx, "shell", "am", "start",
		"-a", "android.intent.action.VIEW",
		"-d", "file://"+devicePath,
		"-t", "application/octet-stream",
		"-n", AppPackage+"/eu.kanade.tachiyomi.ui.main.MainActivity")
	if err != nil {
		return err
	}
	if strings.Contains(out, "Error") {
		return fmt.Errorf("view intent: %s", out)
	}
	return nil
}

func (e *Emulator) PullAppDB(ctx context.Context, destDir string) (string, error) {
	if err := e.ForceStopApp(ctx); err != nil {
		return "", err
	}
	return e.pullAppDBFiles(ctx, destDir)
}

func (e *Emulator) PullAppDBLive(ctx context.Context, destDir string) (string, error) {
	return e.pullAppDBFiles(ctx, destDir)
}

func (e *Emulator) pullAppDBFiles(ctx context.Context, destDir string) (string, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	var dbPath string
	for _, name := range []string{"tachiyomi.db", "tachiyomi.db-wal", "tachiyomi.db-shm"} {
		local := filepath.Join(destDir, name)
		cmd := adbCommand(ctx, e.Serial, "exec-out", "run-as", AppPackage, "cat", deviceDBDir+"/"+name)
		data, err := cmd.Output()
		if err != nil {
			if name == "tachiyomi.db" {
				return "", fmt.Errorf("pull %s: %w", name, err)
			}
			continue
		}
		if err := os.WriteFile(local, data, 0o644); err != nil {
			return "", err
		}
		if name == "tachiyomi.db" {
			dbPath = local
		}
	}
	return dbPath, nil
}

func (e *Emulator) ReadSyncPrefs(ctx context.Context) (string, error) {
	return e.adbRepeatable(ctx, nil, "shell", "run-as", AppPackage, "cat", "shared_prefs/"+prefsFile)
}

func (e *Emulator) LastSyncTimestamp(ctx context.Context) (int64, error) {
	xml, err := e.ReadSyncPrefs(ctx)
	if err != nil {
		return 0, err
	}
	return parseLongPref(xml, "__APP_STATE_last_sync_timestamp"), nil
}

type SyncBaseline struct {
	SyncedAt    int64
	LastErrorAt int64
}

func (e *Emulator) SyncBaseline(ctx context.Context) (SyncBaseline, error) {
	syncedAt, err := e.LastSyncTimestamp(ctx)
	if err != nil {
		return SyncBaseline{}, err
	}
	lastError, err := e.LastSyncError(ctx)
	if err != nil {
		return SyncBaseline{}, err
	}
	return SyncBaseline{SyncedAt: syncedAt, LastErrorAt: lastError.When}, nil
}

type SyncFailedError struct {
	SyncError
}

func (f *SyncFailedError) Error() string {
	return "the app reported a failed sync: " + f.Text
}

func (e *Emulator) WaitForSyncResult(ctx context.Context, base SyncBaseline, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if ts, err := e.LastSyncTimestamp(ctx); err == nil && ts > base.SyncedAt {
			return nil
		}
		if failed, err := e.LastSyncError(ctx); err == nil && failed.When > base.LastErrorAt {
			return &SyncFailedError{failed}
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("%s: no sync finished or failed within %s", e.AVD, timeout)
}

func parseLongPref(xml, name string) int64 {
	marker := fmt.Sprintf(`name="%s" value="`, name)
	i := strings.Index(xml, marker)
	if i < 0 {
		return 0
	}
	rest := xml[i+len(marker):]
	j := strings.IndexByte(rest, '"')
	if j < 0 {
		return 0
	}
	var v int64
	fmt.Sscanf(rest[:j], "%d", &v)
	return v
}
