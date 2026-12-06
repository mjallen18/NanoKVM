package nebula

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Paths are variables so tests can point them at a temp dir.
var (
	NebulaPath = "/usr/sbin/nebula"
	ConfigPath = "/etc/nebula/config.yml"
)

const (
	DefaultTunDev = "nebula1"
	maxErrLen     = 2048
)

// Summary is the part of the config that is safe to show and that status needs.
type Summary struct {
	TunDev      string
	Lighthouses []string
}

func ParseSummary(yamlText []byte) (Summary, error) {
	var cfg struct {
		Tun struct {
			Dev string `yaml:"dev"`
		} `yaml:"tun"`
		Lighthouse struct {
			Hosts []string `yaml:"hosts"`
		} `yaml:"lighthouse"`
	}
	if err := yaml.Unmarshal(yamlText, &cfg); err != nil {
		return Summary{}, err
	}

	s := Summary{TunDev: cfg.Tun.Dev, Lighthouses: cfg.Lighthouse.Hosts}
	if s.TunDev == "" {
		s.TunDev = DefaultTunDev
	}
	return s, nil
}

// ValidateConfig runs `nebula -test` against exactly these bytes. The returned
// error carries nebula's output, minus any key material, capped in size.
func ValidateConfig(yamlText []byte) error {
	f, err := os.CreateTemp("", "nebula-config-*.yml")
	if err != nil {
		return err
	}
	defer func() {
		_ = os.Remove(f.Name())
	}()

	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(yamlText); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	out, err := exec.Command(NebulaPath, "-test", "-config", f.Name()).CombinedOutput()
	if err == nil {
		return nil
	}

	msg := redact(string(out))
	if msg == "" {
		msg = err.Error()
	}
	return errors.New(msg)
}

func redact(out string) string {
	var kept []string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "PRIVATE KEY") {
			continue
		}
		kept = append(kept, line)
	}

	msg := strings.TrimSpace(strings.Join(kept, "\n"))
	if len(msg) > maxErrLen {
		msg = msg[:maxErrLen]
	}
	return msg
}

// SaveConfig atomically writes the config, readable by root only.
func SaveConfig(yamlText []byte) error {
	dir := filepath.Dir(ConfigPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	f, err := os.CreateTemp(dir, ".config-*.yml")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		_ = os.Remove(tmp)
	}()

	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(yamlText); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	return os.Rename(tmp, ConfigPath)
}
