package nebula

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// initScript runs a copy of kvmapp/system/init.d/S98nebula under BusyBox (the
// device's userland) with every device path pointed into a temp dir.
type initScript struct {
	t       *testing.T
	dir     string
	busybox string
	script  string
	pidfile string
	daemon  string
}

func newInitScript(t *testing.T) *initScript {
	t.Helper()
	busybox, err := exec.LookPath("busybox")
	if err != nil {
		t.Skip("busybox not on PATH")
	}
	dir := t.TempDir()

	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, applet := range []string{"sh", "start-stop-daemon", "cat", "kill", "rm", "sleep", "echo", "printf", "["} {
		if err := os.Symlink(busybox, filepath.Join(bin, applet)); err != nil {
			t.Fatal(err)
		}
	}

	src, err := os.ReadFile("../../../../kvmapp/system/init.d/S98nebula")
	if err != nil {
		t.Fatal(err)
	}
	s := &initScript{
		t:       t,
		dir:     dir,
		busybox: busybox,
		script:  filepath.Join(dir, "S98nebula"),
		pidfile: filepath.Join(dir, "nebula.pid"),
		daemon:  filepath.Join(dir, "nebula"),
	}
	body := strings.NewReplacer(
		`DAEMON="/usr/sbin/nebula"`, `DAEMON="`+s.daemon+`"`,
		`CONFIG="/etc/nebula/config.yml"`, `CONFIG="`+filepath.Join(dir, "config.yml")+`"`,
		`PIDFILE="/var/run/nebula.pid"`, `PIDFILE="`+s.pidfile+`"`,
	).Replace(string(src))
	if err := os.WriteFile(s.script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yml"), []byte("pki: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return s
}

// fakeDaemon writes a `nebula` that passes -test and then runs `body`.
func (s *initScript) fakeDaemon(body string) {
	script := "#!" + s.busybox + " sh\n[ \"$1\" = -test ] && exit 0\n" + body + "\n"
	if err := os.WriteFile(s.daemon, []byte(script), 0o755); err != nil {
		s.t.Fatal(err)
	}
}

func (s *initScript) run(action string) (string, error) {
	out, err := exec.Command(s.busybox, "sh", s.script, action).CombinedOutput()
	return string(out), err
}

func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

func TestInitScript_StopIgnoresForeignPid(t *testing.T) {
	s := newInitScript(t)
	s.fakeDaemon("while :; do sleep 1; done")

	// A stale pidfile whose PID now belongs to some other process.
	other := exec.Command(s.busybox, "sleep", "30")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Process.Kill(); _, _ = other.Process.Wait() })
	if err := os.WriteFile(s.pidfile, []byte(strconv.Itoa(other.Process.Pid)), 0o644); err != nil {
		t.Fatal(err)
	}

	if out, err := s.run("stop"); err != nil {
		t.Fatalf("stop: %v\n%s", err, out)
	}
	time.Sleep(200 * time.Millisecond)
	if !alive(other.Process.Pid) {
		t.Fatal("stop killed a process that is not nebula")
	}
}

func TestInitScript_StartFailsWhenDaemonDies(t *testing.T) {
	s := newInitScript(t)
	s.fakeDaemon("exit 1")

	if out, err := s.run("start"); err == nil {
		t.Fatalf("start reported success for a daemon that exited\n%s", out)
	}
}

func TestInitScript_StartStop(t *testing.T) {
	s := newInitScript(t)
	s.fakeDaemon("while :; do sleep 1; done")

	if out, err := s.run("start"); err != nil {
		t.Fatalf("start: %v\n%s", err, out)
	}
	b, err := os.ReadFile(s.pidfile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if !alive(pid) {
		t.Fatal("daemon not running after start")
	}

	if out, err := s.run("stop"); err != nil {
		t.Fatalf("stop: %v\n%s", err, out)
	}
	time.Sleep(200 * time.Millisecond)
	if alive(pid) {
		t.Fatal("daemon still running after stop")
	}
}

// isRunning must not trust a PID that belongs to another program.
func TestProcessRunning_ForeignPid(t *testing.T) {
	newSandbox(t)
	if err := os.WriteFile(PidPath, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}
	if processRunning() {
		t.Fatal("test binary's PID reported as a running nebula")
	}
}
