package goal

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"trama/core/internal/analysis"
	"trama/core/internal/projectdata"
)

var (
	ErrInvalidProfile = errors.New("invalid verification profile")
	ErrNoChecks       = errors.New("no configured verification checks")
	ErrChecksRunning  = errors.New("verification checks are running")
)

const MaxProfileChecks = 32

type VerificationProfile struct {
	Automatic   bool           `json:"automatic"`
	Checks      []ProfileCheck `json:"checks"`
	ReviewAgent string         `json:"reviewAgent,omitempty"`
	FixAttempts int            `json:"fixAttempts,omitempty"`
}

type ProfileCheck struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Command   string `json:"command"`
	Automatic bool   `json:"automatic"`
}

func SuggestedChecks(commands analysis.LocalCommands) []ProfileCheck {
	checks := []ProfileCheck{}
	if commands.TestCommand != "" {
		checks = append(checks, ProfileCheck{ID: "tests", Name: "Tests", Command: commands.TestCommand, Automatic: true})
	}
	if (commands.Preview.Kind == analysis.PreviewApp || commands.Preview.Kind == analysis.PreviewBuild) &&
		commands.Preview.Command != "" && commands.Preview.Command != commands.TestCommand {
		checks = append(checks, ProfileCheck{ID: "build", Name: "Build", Command: commands.Preview.Command, Automatic: true})
	}
	return checks
}

func (s *Service) profilePath(projectID string) string {
	return filepath.Join(projectdata.Directory(s.dataRoot, projectID), "Verification.json")
}

func (s *Service) Profile(projectID string) (*VerificationProfile, error) {
	data, err := os.ReadFile(s.profilePath(projectID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var profile VerificationProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return nil, err
	}
	if err := profile.normalize(); err != nil {
		return nil, err
	}
	return &profile, nil
}

func (s *Service) SaveProfile(projectID string, profile VerificationProfile) (VerificationProfile, error) {
	if err := profile.normalize(); err != nil {
		return VerificationProfile{}, err
	}
	data, err := json.MarshalIndent(profile, "", "  ")
	if err == nil {
		err = projectdata.Write(s.profilePath(projectID), append(data, '\n'), true)
	}
	return profile, err
}

func (p *VerificationProfile) normalize() error {
	if len(p.Checks) > MaxProfileChecks ||
		!slices.Contains([]string{"", "codex", "claude"}, p.ReviewAgent) ||
		p.FixAttempts < 0 || p.FixAttempts > 3 {
		return ErrInvalidProfile
	}
	if p.Checks == nil {
		p.Checks = []ProfileCheck{}
	}
	seen := make(map[string]bool, len(p.Checks))
	for i := range p.Checks {
		check := &p.Checks[i]
		check.Name = strings.TrimSpace(check.Name)
		check.Command = strings.TrimSpace(check.Command)
		if len(check.ID) == 0 || len(check.ID) > 64 || strings.ContainsAny(check.ID, " \t\r\n\x00") || seen[check.ID] ||
			check.Name == "" || len(check.Name) > 120 || strings.ContainsAny(check.Name, "\r\n\x00") || !validCommand(check.Command) {
			return ErrInvalidProfile
		}
		seen[check.ID] = true
	}
	return nil
}

func (p *VerificationProfile) selectedChecks(checkID string, automatic bool) []ProfileCheck {
	if p == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(p.Checks), func(check ProfileCheck) bool {
		return checkID != "" && check.ID != checkID || automatic && !check.Automatic
	})
}
