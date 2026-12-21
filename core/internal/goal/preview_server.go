package goal

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"trama/core/internal/analysis"
)

type previewProcess struct {
	cancel context.CancelFunc
	done   chan struct{}
	err    error // available after done is closed
	mu     sync.Mutex
	output testOutput
}

func (p *previewProcess) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.output.Write(data)
}

func (p *previewProcess) capture(result *Verification) {
	p.mu.Lock()
	defer p.mu.Unlock()
	result.Output = strings.ToValidUTF8(p.output.buffer.String(), "�")
	result.Truncated = p.output.truncated
}

func (p *previewProcess) stop() {
	p.cancel()
	<-p.done
}

func loopbackURL(value string) (string, error) {
	if len(value) > MaxPromptBytes {
		return "", ErrInvalidPreview
	}
	address, err := url.Parse(strings.TrimSpace(value))
	if err != nil || address.Scheme != "http" || address.User != nil || address.Opaque != "" ||
		(address.Hostname() != "127.0.0.1" && address.Hostname() != "localhost" && address.Hostname() != "::1") {
		return "", ErrInvalidPreview
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil || port < 1 || port > 65535 {
		return "", ErrInvalidPreview
	}
	address.Host = net.JoinHostPort(address.Hostname(), strconv.Itoa(port))
	if address.Path == "" {
		address.Path = "/"
	}
	return address.String(), nil
}

func previewAddress(recipe analysis.PreviewRecipe) (string, string, error) {
	address := recipe.URL
	host := "127.0.0.1"
	port := "0"
	if !strings.Contains(address, analysis.Port) {
		var err error
		address, err = loopbackURL(address)
		if err != nil {
			return "", "", err
		}
		parsed, _ := url.Parse(address)
		host = parsed.Hostname()
		port = parsed.Port()
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if err != nil {
		return "", "", fmt.Errorf("could not reserve preview port %s: %w", port, err)
	}
	port = strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	if err := listener.Close(); err != nil {
		return "", "", err
	}
	address, err = loopbackURL(strings.ReplaceAll(address, analysis.Port, port))
	return address, port, err
}

func (s *Service) startPreviewServer(ctx context.Context, g *execution, recipe analysis.PreviewRecipe, revision string) Verification {
	result := Verification{Command: recipe.Command, Revision: revision, Status: passed}
	fail := func(err error) Verification {
		result.Status = "failed"
		if errors.Is(err, context.DeadlineExceeded) {
			result.Status = "timedOut"
		}
		if errors.Is(err, context.Canceled) {
			result.Status = "interrupted"
		}
		result.Output = strings.TrimSpace(result.Output + "\n" + err.Error())
		result.FinishedAt = time.Now().UnixMilli()
		return result
	}
	address, port, err := previewAddress(recipe)
	if err != nil {
		return fail(err)
	}
	runCtx, cancel := context.WithCancel(s.runContext)
	process := &previewProcess{cancel: cancel, done: make(chan struct{})}
	cmd := localCommand(runCtx, "/bin/sh", "-c", recipe.Command)
	cmd.Dir = g.previewDir
	cmd.Env = append(cmd.Environ(), "TRAMA_PORT="+port)
	cmd.Stdout, cmd.Stderr = process, process
	if err := cmd.Start(); err != nil {
		cancel()
		return fail(err)
	}
	go func() {
		process.err = cmd.Wait()
		close(process.done)
	}()

	startup, stopStartup := context.WithTimeout(ctx, 90*time.Second)
	defer stopStartup()
	if err := waitForPreview(startup, process, address); err != nil {
		process.stop()
		process.capture(&result)
		return fail(err)
	}
	g.info.PreviewURL = address
	g.previewProcess = process
	g.closeServer = process.stop
	process.capture(&result)
	result.FinishedAt = time.Now().UnixMilli()
	go s.watchPreview(g, process, result)
	return result
}

func waitForPreview(ctx context.Context, process *previewProcess, address string) error {
	client := &http.Client{Timeout: 500 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-process.done:
			return serverExit(process.err)
		case <-ctx.Done():
			return fmt.Errorf("waiting for %s: %w", address, ctx.Err())
		case <-ticker.C:
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
			if err != nil {
				return err
			}
			response, err := client.Do(request)
			if err == nil {
				response.Body.Close()
				select {
				case <-process.done:
					return serverExit(process.err)
				default:
					return nil
				}
			}
		}
	}
}

func serverExit(err error) error {
	if err != nil {
		return fmt.Errorf("preview server exited: %w", err)
	}
	return errors.New("preview server exited instead of continuing to serve HTTP")
}

func (s *Service) watchPreview(g *execution, process *previewProcess, result Verification) {
	<-process.done
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.previewProcess != process {
		return
	}
	process.capture(&result)
	result.Status = "failed"
	result.Output = strings.TrimSpace(result.Output + "\n" + serverExit(process.err).Error())
	if err := g.clearPreview(); err != nil {
		result.Output += "\n" + err.Error()
	}
	result.FinishedAt = time.Now().UnixMilli()
	g.info.Build = &result
	g.info.UpdatedAt = max(g.info.UpdatedAt+1, result.FinishedAt)
	s.record(&g.info)
}
