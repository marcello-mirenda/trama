package projectdata

import (
	"errors"
	"os"
	"path/filepath"
)

func DefaultDirectory() (string, error) {
	if override := os.Getenv("TRAMA_DATA_DIR"); override != "" {
		return filepath.Abs(override)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "Trama"), nil
}

func Directory(root, projectID string) string {
	return filepath.Join(root, "Projects", projectID)
}

func Write(path string, content []byte, replace bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".trama-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(content)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if replace {
		return os.Rename(file.Name(), path)
	}
	return os.Link(file.Name(), path)
}
