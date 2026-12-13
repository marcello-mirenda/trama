package repository

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestConcurrentSaveFromSameVersion(t *testing.T) {
	p := &Project{root: t.TempDir()}
	path := filepath.Join(p.root, "script")
	if err := os.WriteFile(path, []byte("original"), 0700); err != nil {
		t.Fatal(err)
	}
	initial, err := p.ReadFile("script")
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		doc Document
		err error
	}
	results := make(chan result, 2)
	for _, content := range []string{"one", "two"} {
		go func() {
			doc, err := p.SaveFile("script", initial.Version, content)
			results <- result{doc, err}
		}()
	}
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	if winner.err != nil || !errors.Is(loser.err, ErrFileChanged) {
		t.Fatalf("save errors: %v, %v", winner.err, loser.err)
	}
	got, err := p.ReadFile("script")
	if err != nil || got != winner.doc || (got.Content != "one" && got.Content != "two") {
		t.Fatalf("read back %+v, %v; winner %+v", got, err, winner.doc)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0700 {
		t.Errorf("permissions changed to %v", info.Mode())
	}
}
