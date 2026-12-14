package goal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClaudeBedrockEnvironment(t *testing.T) {
	home := t.TempDir()
	settings := filepath.Join(home, ".claude")
	if err := os.Mkdir(settings, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings, "settings.json"), []byte(`{
		"model": "eu.anthropic.example",
		"awsAuthRefresh": "ignored-refresh-command",
		"env": {
			"CLAUDE_CODE_USE_BEDROCK": "1",
			"AWS_BEARER_TOKEN_BEDROCK": "fixture",
			"AWS_REGION": "eu-west-1",
			"NODE_OPTIONS": "--require ignored.js"
		}
	}`), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name    string
		input   []string
		want    []string
		bedrock bool
	}{
		{
			name:    "Finder reads user settings",
			want:    []string{useBedrock + "=1", "AWS_BEARER_TOKEN_BEDROCK=fixture", "AWS_REGION=eu-west-1", "ANTHROPIC_MODEL=eu.anthropic.example"},
			bedrock: true,
		},
		{
			name:    "inherited credentials take precedence",
			input:   []string{"AWS_PROFILE=work", "AWS_REGION=eu-west-3", "ANTHROPIC_MODEL=explicit"},
			want:    []string{useBedrock + "=1"},
			bedrock: true,
		},
		{
			name:  "explicit disable overrides user settings",
			input: []string{useBedrock + "=0"},
		},
		{
			name:  "explicit Vertex provider overrides Bedrock settings",
			input: []string{"CLAUDE_CODE_USE_VERTEX=1"},
		},
		{
			name:    "explicit environment without settings",
			input:   []string{"CLAUDE_CONFIG_DIR=" + t.TempDir(), useBedrock + "=1", "AWS_REGION=eu-west-1"},
			bedrock: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inherited := append([]string{"HOME=" + home}, tt.input...)
			want := append(slices.Clone(inherited), tt.want...)
			got, bedrock := claudeBedrockEnvironment(inherited)
			slices.Sort(got)
			slices.Sort(want)
			if bedrock != tt.bedrock || !slices.Equal(got, want) {
				t.Fatalf("Bedrock mode %t, environment %q; want mode %t and %q", bedrock, got, tt.bedrock, want)
			}
		})
	}
}

func TestClaudeAuthenticationGuidanceFollowsProvider(t *testing.T) {
	for _, tt := range []struct {
		diagnostic string
		bedrock    bool
		want       string
	}{
		{"Not logged in", false, "claude auth login"},
		{"Not logged in", true, "aws sso login"},
		{"ExpiredTokenException (403)", true, "aws sso login"},
		{"AccessDeniedException (403)", true, "Amazon Bedrock denied access"},
	} {
		got := claudeError(tt.diagnostic, tt.bedrock, "fallback").Error()
		if !strings.Contains(got, tt.want) || tt.bedrock && strings.Contains(got, "claude auth login") {
			t.Errorf("claudeError(%q, %t) = %q; want %q", tt.diagnostic, tt.bedrock, got, tt.want)
		}
	}
}
