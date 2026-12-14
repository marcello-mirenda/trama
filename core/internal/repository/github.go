package repository

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var githubOrigin = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+)/?$`)
var (
	ErrOrigin     = errors.New("Configure a single GitHub.com HTTPS or SSH push URL for origin.")
	ErrGitHubAuth = errors.New("Install GitHub CLI and sign in with gh auth login for github.com.")
	ErrPush       = errors.New("Push failed. Check Git credentials and remote branch history.")
	ErrCreatePR   = errors.New("Branch pushed. Check GitHub for an existing pull request, the target branch and your permissions.")
)

func (p *Project) GitHubOrigin(ctx context.Context) (string, error) {
	raw, err := git(ctx, p.root, "remote", "get-url", "--push", "--all", "origin")
	match := githubOrigin.FindStringSubmatch(strings.TrimSpace(raw))
	if err != nil || match == nil {
		return "", ErrOrigin
	}
	name := strings.TrimSuffix(match[1], ".git")
	if strings.HasSuffix(name, "/") {
		return "", ErrOrigin
	}
	return name, nil
}

func (p *Project) CreatePullRequest(ctx context.Context, id, commit, repo, title, body string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	b, err := p.storedProposal(ctx, id)
	if err != nil {
		return "", err
	}
	status, err := p.proposalStatus(ctx, b, b.Target)
	if err != nil {
		return "", err
	}
	if b.Commit != commit || status != "ready" {
		return "", ErrProposalRef
	}
	origin, err := p.GitHubOrigin(ctx)
	if err != nil || origin != repo {
		return "", ErrOrigin
	}
	command := func(name string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = p.root
		for _, entry := range cmd.Environ() {
			if !strings.HasPrefix(entry, "GIT_") {
				cmd.Env = append(cmd.Env, entry)
			}
		}
		cmd.Env = append(cmd.Env, "GH_PROMPT_DISABLED=1", "GH_HOST=github.com", "GIT_TERMINAL_PROMPT=0")
		return cmd
	}
	if command("gh", "auth", "status", "--hostname", "github.com").Run() != nil {
		return "", ErrGitHubAuth
	}
	if command("git", "-c", "push.followTags=false", "push", "--no-force", "--recurse-submodules=no", "origin", b.Commit+":"+headsPrefix+b.Branch).Run() != nil {
		return "", ErrPush
	}
	cmd := command("gh", "pr", "create", "--repo", "github.com/"+repo, "--base", b.Target, "--head", b.Branch, "--title", title, "--body-file", "-")
	cmd.Stdin = strings.NewReader(body)
	out, err := cmd.Output()
	link := strings.TrimSpace(string(out))
	if err != nil || !strings.HasPrefix(link, "https://github.com/") {
		return "", ErrCreatePR
	}
	return link, nil
}
