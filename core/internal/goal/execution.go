package goal

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"trama/core/internal/projectdata"
)

var ErrInvalidExecution = errors.New("invalid execution settings")

// Model IDs can also be provider-specific identifiers, such as Bedrock ARNs.
var modelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@+\[\]-]{0,255}$`)

type ModelSettings struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type ReviewGoModels struct {
	Correctness  ModelSettings `json:"correctness"`
	TestCoverage ModelSettings `json:"testCoverage"`
}

type ExecutionSettings struct {
	Primary   ModelSettings  `json:"primary"`
	Subagents ModelSettings  `json:"subagents"`
	ReviewGo  ReviewGoModels `json:"reviewGo"`
}

type ExecutionProfile struct {
	Codex  ExecutionSettings `json:"codex"`
	Claude ExecutionSettings `json:"claude"`
}

func (m *ModelSettings) normalize(agent string, primary bool) error {
	m.Model = strings.TrimSpace(m.Model)
	m.Effort = strings.TrimSpace(m.Effort)
	if m.Model != "" && !modelID.MatchString(m.Model) {
		return ErrInvalidExecution
	}
	efforts := []string{"", "low", "medium", "high", "xhigh", "max"}
	if agent == "codex" {
		efforts = append(efforts, "none", "minimal", "ultra", "persistent")
	} else if primary {
		efforts = append(efforts, "ultracode")
	}
	if !slices.Contains(efforts, m.Effort) {
		return ErrInvalidExecution
	}
	return nil
}

func (config *ExecutionSettings) normalize(agent string) error {
	if agent != "codex" && agent != "claude" {
		if *config == (ExecutionSettings{}) {
			return nil
		}
		return ErrInvalidExecution
	}
	if err := config.Primary.normalize(agent, true); err != nil {
		return err
	}
	if err := config.Subagents.normalize(agent, false); err != nil {
		return err
	}
	if agent == "claude" && config.ReviewGo != (ReviewGoModels{}) {
		return ErrInvalidExecution
	}
	if err := config.ReviewGo.Correctness.normalize(agent, false); err != nil {
		return err
	}
	return config.ReviewGo.TestCoverage.normalize(agent, false)
}

func (p *ExecutionProfile) normalize() error {
	if err := p.Codex.normalize("codex"); err != nil {
		return err
	}
	return p.Claude.normalize("claude")
}

func (s *Service) executionProfilePath(projectID string) string {
	return filepath.Join(projectdata.Directory(s.dataRoot, projectID), "Execution.json")
}

func (s *Service) ExecutionProfile(projectID string) (ExecutionProfile, error) {
	var profile ExecutionProfile
	data, err := os.ReadFile(s.executionProfilePath(projectID))
	if errors.Is(err, os.ErrNotExist) {
		return profile, nil
	}
	if err != nil {
		return profile, err
	}
	if err := json.Unmarshal(data, &profile); err != nil {
		return profile, err
	}
	err = profile.normalize()
	return profile, err
}

func (s *Service) SaveExecutionProfile(projectID string, profile ExecutionProfile) (ExecutionProfile, error) {
	if err := profile.normalize(); err != nil {
		return ExecutionProfile{}, err
	}
	data, err := json.MarshalIndent(profile, "", "  ")
	if err == nil {
		err = projectdata.Write(s.executionProfilePath(projectID), append(data, '\n'), true)
	}
	return profile, err
}

// A task snapshots the requested settings. Omitted settings use the project
// profile; an explicit empty object restores the provider's defaults.
func (s *Service) TaskExecution(projectID, agent, skill string, requested *ExecutionSettings) (ExecutionSettings, error) {
	var config ExecutionSettings
	if requested != nil {
		config = *requested
	} else if agent == "codex" || agent == "claude" {
		profile, err := s.ExecutionProfile(projectID)
		if err != nil {
			return config, err
		}
		if agent == "codex" {
			config = profile.Codex
		} else {
			config = profile.Claude
		}
	}
	if err := config.normalize(agent); err != nil {
		return config, err
	}
	if skill != reviewGoSkillID {
		config.ReviewGo = ReviewGoModels{}
	}
	return config, nil
}
