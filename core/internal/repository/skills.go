package repository

import (
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"
)

var skillName = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")

func validSkillPath(name string) bool {
	parts := strings.Split(name, "/")
	n := len(parts)
	return validatePath(name) == nil && n >= 4 && parts[n-1] == "SKILL.md" && parts[n-3] == "skills" && (parts[n-4] == ".agents" || parts[n-4] == ".claude")
}

func (p *Project) CreateSkill(name string) (Document, error) {
	dir := path.Dir(name)
	slug := path.Base(dir)
	if !validSkillPath(name) || strings.Count(name, "/") != 3 || len(slug) > 64 || !skillName.MatchString(slug) {
		return Document{}, ErrInvalidPath
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return Document{}, err
	}
	defer root.Close()
	var current string
	for part := range strings.SplitSeq(dir, "/") {
		current = path.Join(current, part)
		if err := root.Mkdir(current, 0755); err != nil && !errors.Is(err, os.ErrExist) {
			return Document{}, err
		}
		info, err := root.Lstat(current)
		if err != nil {
			return Document{}, err
		}
		if !info.IsDir() {
			return Document{}, ErrUnsupportedFile
		}
	}
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return Document{}, err
	}
	content := fmt.Sprintf("---\nname: %q\ndescription: Describe what this skill does and when to use it.\n---\n\n# %s\n\nAdd instructions here.\n", slug, slug)
	_, err = file.WriteString(content)
	if err = errors.Join(err, file.Close()); err != nil {
		root.Remove(name)
		return Document{}, err
	}
	return Document{Content: content, Version: digest([]byte(content))}, nil
}

func (p *Project) DeleteSkill(name, version string) error {
	if !validSkillPath(name) {
		return ErrInvalidPath
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return err
	}
	defer root.Close()
	doc, _, err := readDocument(root, name)
	if err != nil {
		return err
	}
	if doc.Version != version {
		return ErrFileChanged
	}
	return root.Remove(name)
}
