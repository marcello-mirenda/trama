package projectdata

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteCreateAndReplace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	path := filepath.Join(dir, "report.md")
	for _, step := range []struct {
		content string
		replace bool
		wantErr error
		want    string
	}{
		{"original", false, nil, "original"},
		{"duplicate", false, os.ErrExist, "original"},
		{"edited", true, nil, "edited"},
	} {
		if err := Write(path, []byte(step.content), step.replace); !errors.Is(err, step.wantErr) {
			t.Fatalf("Write(%q): %v, want %v", step.content, err, step.wantErr)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != step.want {
			t.Fatalf("after %q: got %q, %v, want %q", step.content, data, err, step.want)
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("unexpected directory contents: %v, %v", entries, err)
		}
	}
}
