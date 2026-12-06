package nebula

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"NanoKVM-Server/authn"

	"github.com/gin-gonic/gin"
)

type sandbox struct {
	calls   []string
	running bool
}

// newSandbox points every device path at a temp dir and records init-script calls.
func newSandbox(t *testing.T) *sandbox {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	sb := &sandbox{}

	saved := []*string{&NebulaPath, &ConfigPath, &ScriptPath, &ScriptBackupPath, &PidPath}
	old := make([]string, len(saved))
	for i, p := range saved {
		old[i] = *p
	}
	oldRun, oldRunning := runScript, isRunning
	t.Cleanup(func() {
		for i, p := range saved {
			*p = old[i]
		}
		runScript, isRunning = oldRun, oldRunning
	})

	NebulaPath = filepath.Join(dir, "usr/sbin/nebula")
	ConfigPath = filepath.Join(dir, "etc/nebula/config.yml")
	ScriptPath = filepath.Join(dir, "etc/init.d/S98nebula")
	ScriptBackupPath = filepath.Join(dir, "kvmapp/S98nebula")
	PidPath = filepath.Join(dir, "nebula.pid")

	writeFile(t, NebulaPath, "#!/bin/sh\nexit 0\n", 0o755)
	writeFile(t, ScriptBackupPath, "#!/bin/sh\n", 0o755)

	runScript = func(action string) error {
		sb.calls = append(sb.calls, action)
		return nil
	}
	isRunning = func() bool { return sb.running }
	return sb
}

func writeFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

type rspBody struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func call(t *testing.T, h gin.HandlerFunc, method, body string) (rspBody, string) {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, "/", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	h(c)

	var rsp rspBody
	if err := json.Unmarshal(w.Body.Bytes(), &rsp); err != nil {
		t.Fatalf("bad json %q: %v", w.Body.String(), err)
	}
	return rsp, w.Body.String()
}

func configBody(t *testing.T, cfg string) string {
	b, err := json.Marshal(map[string]string{"config": cfg})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSaveConfig_RestartsOnlyWhenRunning(t *testing.T) {
	s := NewService()
	for _, running := range []bool{true, false} {
		sb := newSandbox(t)
		sb.running = running

		rsp, raw := call(t, s.SetConfig, http.MethodPost, configBody(t, "pki: {}\n"))
		if rsp.Code != 0 {
			t.Fatalf("running=%v: %s", running, raw)
		}

		want := 0
		if running {
			want = 1
		}
		if len(sb.calls) != want || (want == 1 && sb.calls[0] != "restart") {
			t.Fatalf("running=%v: calls %v", running, sb.calls)
		}
	}
}

func TestSetConfig_InvalidReturnsCode2(t *testing.T) {
	newSandbox(t)
	writeFile(t, NebulaPath, "#!/bin/sh\necho 'bad cert'\nexit 1\n", 0o755)

	rsp, _ := call(t, NewService().SetConfig, http.MethodPost, configBody(t, "pki: {}\n"))
	if rsp.Code != -2 || !strings.Contains(rsp.Msg, "bad cert") {
		t.Fatalf("got code %d msg %q", rsp.Code, rsp.Msg)
	}
	if _, err := os.Stat(ConfigPath); !os.IsNotExist(err) {
		t.Fatalf("config written despite failed validation: %v", err)
	}
}

func TestGetConfig_NeverReturnsKey(t *testing.T) {
	newSandbox(t)
	writeFile(t, ConfigPath, "pki:\n  key: |\n    -----BEGIN NEBULA X25519 PRIVATE KEY-----\n    abc\nlighthouse:\n  hosts: [\"10.1.1.1\"]\n", 0o600)

	rsp, raw := call(t, NewService().GetConfig, http.MethodGet, "")
	if rsp.Code != 0 {
		t.Fatal(raw)
	}
	if strings.Contains(raw, "PRIVATE KEY") || strings.Contains(raw, "pki") {
		t.Fatalf("response leaks config: %s", raw)
	}
	if !strings.Contains(string(rsp.Data), `"exists":true`) || !strings.Contains(string(rsp.Data), "10.1.1.1") {
		t.Fatalf("data = %s", rsp.Data)
	}
}

func TestAutostart_TogglesScriptCopy(t *testing.T) {
	sb := newSandbox(t)
	s := NewService()

	if rsp, raw := call(t, s.SetAutostart, http.MethodPost, `{"enabled":true}`); rsp.Code != 0 {
		t.Fatal(raw)
	}
	if _, err := os.Stat(ScriptPath); err != nil {
		t.Fatalf("script not installed: %v", err)
	}

	if rsp, raw := call(t, s.SetAutostart, http.MethodPost, `{"enabled":false}`); rsp.Code != 0 {
		t.Fatal(raw)
	}
	if _, err := os.Stat(ScriptPath); !os.IsNotExist(err) {
		t.Fatalf("script still installed: %v", err)
	}
	if len(sb.calls) != 0 {
		t.Fatalf("autostart ran the script: %v", sb.calls)
	}
}

func TestUninstall_RemovesEverything(t *testing.T) {
	sb := newSandbox(t)
	writeFile(t, ScriptPath, "#!/bin/sh\n", 0o755)
	writeFile(t, ConfigPath, "pki: {}\n", 0o600)

	if rsp, raw := call(t, NewService().Uninstall, http.MethodPost, ""); rsp.Code != 0 {
		t.Fatal(raw)
	}
	for _, p := range []string{NebulaPath, ScriptPath, filepath.Dir(ConfigPath)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still present: %v", p, err)
		}
	}
	if len(sb.calls) != 1 || sb.calls[0] != "stop" {
		t.Fatalf("calls %v, want [stop]", sb.calls)
	}
}

// The official release tarball has nebula and nebula-cert at its root, so
// utils.UnTarGz's returned "top-level dir" is actually a file.
func TestExtractBinary_ReleaseLayout(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "nebula.tar.gz")
	f, err := os.Create(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"nebula-cert", "nebula"} {
		body := "bin:" + name
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.Close()
	_ = gz.Close()
	_ = f.Close()

	got, err := extractBinary(tarPath, filepath.Join(dir, "ws"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(got)
	if string(b) != "bin:nebula" {
		t.Fatalf("extracted %s = %q", got, b)
	}
}

func TestNebulaPermissionInCatalog(t *testing.T) {
	for _, d := range authn.Catalog() {
		if d.Permission == authn.PermNebula {
			if d.Group != authn.GroupServices || d.Risk != authn.RiskInfo {
				t.Fatalf("descriptor %+v", d)
			}
			return
		}
	}
	t.Fatal("nebula permission not in catalog")
}
