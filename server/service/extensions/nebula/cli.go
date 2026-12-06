package nebula

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"NanoKVM-Server/utils"
)

// Paths are variables so tests can point them at a temp dir.
var (
	ScriptPath       = "/etc/init.d/S98nebula"
	ScriptBackupPath = "/kvmapp/system/init.d/S98nebula"
	PidPath          = "/var/run/nebula.pid"
)

// runScript and isRunning are swapped out in tests.
var runScript = func(action string) error {
	script := ScriptPath
	if _, err := os.Stat(script); err != nil {
		script = ScriptBackupPath
	}
	return exec.Command("sh", script, action).Run()
}

var isRunning = func() bool {
	b, err := os.ReadFile(PidPath)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return false
	}
	_, err = os.Stat("/proc/" + strconv.Itoa(pid))
	return err == nil
}

func isInstalled() bool {
	_, err := os.Stat(NebulaPath)
	return err == nil
}

func isConfigured() bool {
	_, err := os.Stat(ConfigPath)
	return err == nil
}

func isAutostart() bool {
	_, err := os.Stat(ScriptPath)
	return err == nil
}

// enableAutostart installs the init script into /etc/init.d, which is what
// makes Buildroot run it at boot.
func enableAutostart() error {
	b, err := os.ReadFile(ScriptBackupPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ScriptPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(ScriptPath, b, 0o755)
}

func disableAutostart() error {
	err := os.Remove(ScriptPath)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// start mirrors Tailscale: starting also enables start at boot.
func start() error {
	if err := utils.EnsurePermission(NebulaPath, 0o100); err != nil {
		return err
	}
	if err := enableAutostart(); err != nil {
		return err
	}
	return runScript("start")
}

func stop() error {
	return runScript("stop")
}

func restart() error {
	return runScript("restart")
}
