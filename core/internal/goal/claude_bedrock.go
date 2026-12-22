package goal

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	useBedrock = "CLAUDE_CODE_USE_BEDROCK"
	useMantle  = "CLAUDE_CODE_USE_MANTLE"
)

var awsCredentialVariables = []string{
	"AWS_PROFILE", "AWS_DEFAULT_PROFILE", "AWS_BEARER_TOKEN_BEDROCK",
	"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN",
	"AWS_ROLE_ARN", "AWS_ROLE_SESSION_NAME", "AWS_WEB_IDENTITY_TOKEN_FILE",
	"AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_CREDENTIALS_FULL_URI",
	"AWS_CONTAINER_AUTHORIZATION_TOKEN", "AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE",
}

func claudeBedrockEnvironment(inherited []string) ([]string, bool) {
	env := make(map[string]string, len(inherited))
	for _, entry := range inherited {
		if name, value, ok := strings.Cut(entry, "="); ok {
			env[name] = value
		}
	}
	if !enabled(env[useBedrock]) && !enabled(env[useMantle]) &&
		(enabled(env["CLAUDE_CODE_USE_VERTEX"]) || enabled(env["CLAUDE_CODE_USE_FOUNDRY"])) {
		return inherited, false
	}

	settings := claudeUserSettings(env)
	value := func(name string) string {
		if value, ok := env[name]; ok {
			return value
		}
		return settings.Env[name]
	}
	if !enabled(value(useBedrock)) && !enabled(value(useMantle)) {
		return inherited, false
	}

	// Choose one source for credential selectors and tokens. Combining them can
	// make the SDK use a different profile or an incomplete set of credentials.
	inheritedCredentials := slices.ContainsFunc(awsCredentialVariables, func(key string) bool { return env[key] != "" })
	for key, value := range settings.Env {
		_, overridden := env[key]
		credential := slices.Contains(awsCredentialVariables, key)
		if overridden || !validEnvValue(value) || (credential && inheritedCredentials) {
			continue
		}
		if credential || isBedrockSetting(key) {
			inherited = append(inherited, key+"="+value)
		}
	}
	if _, overridden := env["ANTHROPIC_MODEL"]; !overridden && settings.Env["ANTHROPIC_MODEL"] == "" &&
		settings.Model != "" && validEnvValue(settings.Model) {
		inherited = append(inherited, "ANTHROPIC_MODEL="+settings.Model)
	}
	return inherited, true
}

type claudeUserConfig struct {
	Env   map[string]string `json:"env"`
	Model string            `json:"model"`
}

func claudeUserSettings(env map[string]string) claudeUserConfig {
	dir := env["CLAUDE_CONFIG_DIR"]
	if dir == "" {
		dir = filepath.Join(env["HOME"], ".claude")
	}
	if !filepath.IsAbs(dir) {
		return claudeUserConfig{}
	}
	file, err := os.Open(filepath.Join(dir, "settings.json"))
	if err != nil {
		return claudeUserConfig{}
	}
	defer file.Close()

	const maxSettingsBytes = 1 << 20
	content, err := io.ReadAll(io.LimitReader(file, maxSettingsBytes+1))
	if err != nil || len(content) > maxSettingsBytes {
		return claudeUserConfig{}
	}
	var settings claudeUserConfig
	if json.Unmarshal(content, &settings) != nil {
		return claudeUserConfig{}
	}
	return settings
}

func enabled(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func validEnvValue(value string) bool {
	return !strings.ContainsRune(value, 0)
}

func isBedrockSetting(name string) bool {
	// Restricted mode still owns hooks, tool permissions and sandbox settings.
	switch name {
	case useBedrock, useMantle, "CLAUDE_CODE_SKIP_BEDROCK_AUTH", "CLAUDE_CODE_SKIP_MANTLE_AUTH",
		"CLAUDE_CODE_SKIP_AWS_CRED_CACHE",
		"AWS_REGION", "AWS_DEFAULT_REGION", "AWS_CONFIG_FILE", "AWS_SHARED_CREDENTIALS_FILE",
		"AWS_SDK_LOAD_CONFIG", "AWS_EC2_METADATA_DISABLED", "AWS_CA_BUNDLE",
		"ANTHROPIC_BEDROCK_BASE_URL", "ANTHROPIC_BEDROCK_MANTLE_BASE_URL", "ANTHROPIC_BEDROCK_REGION_PREFIX", "ANTHROPIC_CUSTOM_HEADERS",
		"ANTHROPIC_MODEL", "ANTHROPIC_DEFAULT_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_SMALL_FAST_MODEL", "ANTHROPIC_SMALL_FAST_MODEL_AWS_REGION",
		"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy", "NODE_EXTRA_CA_CERTS":
		return true
	default:
		return false
	}
}
