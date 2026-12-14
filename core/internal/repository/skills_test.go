package repository

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillPaths(t *testing.T) {
	p := &Project{root: t.TempDir()}
	for _, slug := range []string{"../outside", "Bad", "a--b", "-a", "a-", strings.Repeat("a", 65)} {
		if _, err := p.CreateSkill(".agents/skills/" + slug + "/SKILL.md"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("%q: %v", slug, err)
		}
	}
	name := ".agents/skills/" + strings.Repeat("a", 64) + "/SKILL.md"
	if _, err := p.CreateSkill(name); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".agents", filepath.Join(p.root, ".claude")); err != nil {
		t.Fatal(err)
	}
	if _, err := p.CreateSkill(".claude/skills/new/SKILL.md"); !errors.Is(err, ErrUnsupportedFile) {
		t.Fatal(err)
	}
	doc, err := p.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.DeleteSkill(strings.Replace(name, ".agents", ".claude", 1), doc.Version); !errors.Is(err, ErrUnsupportedFile) {
		t.Fatal(err)
	}
}

func TestDeleteNestedSkill(t *testing.T) {
	p := &Project{root: t.TempDir()}
	dir := "sub/.claude/skills/existing"
	name := dir + "/SKILL.md"
	if _, err := p.CreateSkill(name); !errors.Is(err, ErrInvalidPath) {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(p.root, dir), 0755); err != nil {
		t.Fatal(err)
	}
	sibling := dir + "/example.md"
	for _, file := range []string{name, sibling} {
		if err := os.WriteFile(filepath.Join(p.root, file), []byte("original"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	doc, err := p.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.DeleteSkill(sibling, doc.Version); !errors.Is(err, ErrInvalidPath) {
		t.Fatal(err)
	}
	updated, err := p.SaveFile(name, doc.Version, "updated")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.DeleteSkill(name, doc.Version); !errors.Is(err, ErrFileChanged) {
		t.Fatal(err)
	}
	if err := p.DeleteSkill(name, updated.Version); err != nil {
		t.Fatal(err)
	}
	if kept, err := p.ReadFile(sibling); err != nil || kept != doc {
		t.Fatalf("sibling: %+v, %v", kept, err)
	}
}
