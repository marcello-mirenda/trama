package goal

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trama/core/internal/analysis"
)

var (
	ErrPreviewUnavailable = errors.New("no preview recipe for this revision")
	ErrInvalidPreview     = errors.New("invalid preview command or URL")
)

func (g *execution) clearPreview() error {
	g.previewProcess = nil
	if g.closeServer != nil {
		g.closeServer()
		g.closeServer = nil
	}
	g.info.PreviewURL = ""
	if g.previewDir != "" {
		if err := os.RemoveAll(g.previewDir); err != nil {
			return err
		}
		g.previewDir = ""
	}
	return nil
}

func (s *Service) Preview(ctx context.Context, id, revision, command, address string) (Info, error) {
	g, err := s.lookup(id)
	if err != nil {
		return Info{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.info.Kind.IsDevelopment() {
		return Info{}, ErrDevelopmentOnly
	}
	if err := g.checkRevision(ctx, revision); err != nil {
		return Info{}, err
	}
	recipe := g.previewRecipe
	if command != "" || address != "" {
		command = strings.TrimSpace(command)
		if command == "" || len(command) > MaxPromptBytes || strings.ContainsRune(command, 0) {
			return Info{}, ErrInvalidPreview
		}
		address, err = loopbackURL(address)
		if err != nil {
			return Info{}, err
		}
		recipe = analysis.PreviewRecipe{Kind: analysis.PreviewServer, Command: command, URL: address}
	}
	if recipe.Kind == "" {
		return Info{}, ErrPreviewUnavailable
	}
	if err := g.clearPreview(); err != nil {
		return Info{}, err
	}
	dir, err := os.MkdirTemp(filepath.Dir(g.worktree.Directory()), "trama-preview-")
	if err != nil {
		return Info{}, err
	}
	g.previewDir = dir
	if err := g.worktree.ExportReviewed(ctx, dir); err != nil {
		return Info{}, errors.Join(err, g.clearPreview())
	}
	result := Verification{Command: recipe.Command, Revision: revision, Status: passed, FinishedAt: time.Now().UnixMilli()}
	if recipe.Kind == analysis.PreviewServer {
		result = s.startPreviewServer(ctx, g, recipe, revision)
	} else {
		if recipe.Kind != analysis.PreviewStatic {
			result = verify(ctx, dir, recipe.Command, revision)
		}
		if result.Status == passed {
			if err := g.openPreview(recipe); err != nil {
				result.Status = "failed"
				result.Output += "\n" + err.Error()
			}
		}
	}
	if result.Status != passed {
		if err := g.clearPreview(); err != nil {
			return Info{}, err
		}
	}
	g.info.Build = &result
	g.info.UpdatedAt = max(g.info.UpdatedAt+1, result.FinishedAt)
	s.record(&g.info)
	return g.info, nil
}

func (s *Service) StopPreview(id string) (Info, error) {
	g, err := s.lookup(id)
	if err != nil {
		return Info{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.info.State != inReview {
		return Info{}, ErrClosedGoal
	}
	if err := g.clearPreview(); err != nil {
		return Info{}, err
	}
	g.info.Build = nil
	g.info.UpdatedAt = max(g.info.UpdatedAt+1, time.Now().UnixMilli())
	s.record(&g.info)
	return g.info, nil
}

func (g *execution) openPreview(recipe analysis.PreviewRecipe) error {
	dir := filepath.Join(g.previewDir, recipe.Directory)
	switch recipe.Kind {
	case analysis.PreviewApp:
		apps, _ := filepath.Glob(filepath.Join(dir, "build", "*.app"))
		if len(apps) == 0 {
			return errors.New("Expected an application under build/")
		}
		g.info.PreviewURL = (&url.URL{Scheme: "file", Path: apps[0]}).String()
		return nil
	case analysis.PreviewBuild:
		buildDir := dir
		for _, name := range []string{"dist", "build", "out"} {
			candidate := filepath.Join(dir, name)
			if info, err := os.Lstat(candidate); err != nil || !info.IsDir() {
				continue
			}
			if _, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil {
				dir = candidate
				break
			}
		}
		if dir == buildDir {
			return errors.New("Expected index.html in dist/, build/ or out/")
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	if _, err := root.Stat("index.html"); err != nil {
		root.Close()
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		root.Close()
		return err
	}
	files := http.FileServerFS(root.FS())
	host := listener.Addr().String()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Serve site files only, without directory listings or hidden paths.
		if r.Host != host || strings.Contains(r.URL.Path, "/.") || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasSuffix(r.URL.Path, "/") {
			name += "index.html"
		}
		info, err := root.Stat(name)
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	g.closeServer = func() { server.Close(); listener.Close(); root.Close() }
	go server.Serve(listener)
	g.info.PreviewURL = "http://" + host + "/"
	return nil
}
