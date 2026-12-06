package nebula

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"NanoKVM-Server/utils"

	log "github.com/sirupsen/logrus"
)

const (
	DownloadURL = "https://github.com/slackhq/nebula/releases/latest/download/nebula-linux-riscv64.tar.gz"
	Workspace   = "/root/.nebula"
)

func install() error {
	_ = os.MkdirAll(Workspace, 0o755)
	defer func() {
		_ = os.RemoveAll(Workspace)
	}()

	tarFile := filepath.Join(Workspace, "nebula-linux-riscv64.tar.gz")
	if err := download(tarFile); err != nil {
		log.Errorf("failed to download nebula: %s", err)
		return err
	}

	bin, err := extractBinary(tarFile, filepath.Join(Workspace, "extract"))
	if err != nil {
		log.Errorf("failed to extract nebula: %s", err)
		return err
	}

	if err := utils.MoveFile(bin, NebulaPath); err != nil {
		log.Errorf("failed to move nebula: %s", err)
		return err
	}
	return os.Chmod(NebulaPath, 0o755)
}

func download(target string) error {
	resp, err := http.Get(DownloadURL)
	if err != nil {
		return err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	out, err := os.Create(target)
	if err != nil {
		return err
	}
	defer func() {
		_ = out.Close()
	}()

	_, err = io.Copy(out, resp.Body)
	return err
}

// extractBinary unpacks the release tarball and returns the path of the
// `nebula` binary in it. utils.UnTarGz's return value isn't used: for this
// tarball (files at the root) it names a file, not a directory.
func extractBinary(tarFile, dir string) (string, error) {
	if _, err := utils.UnTarGz(tarFile, dir); err != nil {
		return "", err
	}

	found := ""
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "nebula" {
			found = path
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", errors.New("nebula binary not found in archive")
	}
	return found, nil
}
