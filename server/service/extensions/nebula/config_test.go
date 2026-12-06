package nebula

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeNebula installs a shell script as NebulaPath for the duration of the test.
func fakeNebula(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "nebula")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := NebulaPath
	NebulaPath = p
	t.Cleanup(func() { NebulaPath = old })
	return dir
}

func TestParseSummary_Defaults(t *testing.T) {
	s, err := ParseSummary([]byte("pki: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s, Summary{TunDev: "nebula1"}) {
		t.Fatalf("got %+v", s)
	}
}

func TestParseSummary_CustomDev(t *testing.T) {
	s, err := ParseSummary([]byte("tun: {dev: nk0}\nlighthouse: {hosts: [\"10.1.1.1\", \"10.1.1.14\"]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Summary{TunDev: "nk0", Lighthouses: []string{"10.1.1.1", "10.1.1.14"}}
	if !reflect.DeepEqual(s, want) {
		t.Fatalf("got %+v, want %+v", s, want)
	}
}

func TestParseSummary_Invalid(t *testing.T) {
	if _, err := ParseSummary([]byte("tun: [unclosed\n")); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateConfig_OK(t *testing.T) {
	dir := fakeNebula(t, `echo "$3" > "$(dirname "$0")/path"; exit 0`)
	if err := ValidateConfig([]byte("pki: {}\n")); err != nil {
		t.Fatal(err)
	}
	tested, err := os.ReadFile(filepath.Join(dir, "path"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(strings.TrimSpace(string(tested))); !os.IsNotExist(err) {
		t.Fatalf("temp config %s not removed: %v", tested, err)
	}
}

func TestValidateConfig_ErrorRedacted(t *testing.T) {
	fakeNebula(t, `echo "-----BEGIN NEBULA X25519 PRIVATE KEY-----"; head -c 5000 /dev/zero | tr '\0' x; echo; exit 1`)
	err := ValidateConfig([]byte("pki: {}\n"))
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if strings.Contains(msg, "PRIVATE KEY") {
		t.Fatal("error leaks key line")
	}
	if len(msg) > 2048 {
		t.Fatalf("error is %d bytes, want <= 2048", len(msg))
	}
}

func TestValidateConfig_CRLF(t *testing.T) {
	dir := fakeNebula(t, `cp "$3" "$(dirname "$0")/seen"; exit 0`)
	in := []byte("\xef\xbb\xbfpki:\r\n  ca: x   \r\n")
	if err := ValidateConfig(in); err != nil {
		t.Fatal(err)
	}
	seen, err := os.ReadFile(filepath.Join(dir, "seen"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(seen, in) {
		t.Fatalf("tested %q, want %q", seen, in)
	}
}

func TestSaveConfig_Mode(t *testing.T) {
	old := ConfigPath
	ConfigPath = filepath.Join(t.TempDir(), "etc", "nebula", "config.yml")
	t.Cleanup(func() { ConfigPath = old })

	in := []byte("pki: {}\n")
	if err := SaveConfig(in); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, in) {
		t.Fatalf("saved %q", got)
	}
	fi, _ := os.Stat(ConfigPath)
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", fi.Mode().Perm())
	}
}
