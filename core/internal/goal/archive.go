package goal

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"trama/core/internal/projectdata"
)

const archiveWarning = "The task is available in this session. The local archive could not be updated."

func (s *Service) archive(projectID string) string {
	return filepath.Join(projectdata.Directory(s.dataRoot, projectID), "Tasks")
}

func (s *Service) record(info *Info) error {
	copy := *info
	copy.LiveActivity = ""
	if copy.Warning == archiveWarning {
		copy.Warning = ""
	} else {
		copy.Warning = strings.TrimSuffix(copy.Warning, " "+archiveWarning)
	}
	data, err := json.MarshalIndent(copy, "", "  ")
	if err == nil {
		err = projectdata.Write(filepath.Join(s.archive(copy.ProjectID), copy.ID+".json"), append(data, '\n'), true)
	}
	if err != nil {
		log.Printf("task archive: %v", err)
		info.Warning = strings.TrimSpace(copy.Warning + " " + archiveWarning)
		return err
	}
	info.Warning = copy.Warning
	return nil
}

func (s *Service) archivedTasks(projectID string) (map[string]Info, error) {
	archived := make(map[string]Info)
	entries, err := os.ReadDir(s.archive(projectID))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	for _, entry := range entries {
		id, valid := strings.CutSuffix(entry.Name(), ".json")
		if !valid || entry.IsDir() || !validID(id) {
			continue
		}
		info, readErr := s.readTask(projectID, id)
		if readErr != nil {
			err = readErr
			continue
		}
		archived[id] = info
	}
	return archived, err
}

func (s *Service) History(projectID string) ([]Info, error) {
	archived, err := s.archivedTasks(projectID)
	s.mu.Lock()
	local := make([]*execution, 0, len(s.goals))
	for _, task := range s.goals {
		if task.project.ID() == projectID {
			local = append(local, task)
		}
	}
	s.mu.Unlock()
	for _, task := range local {
		task.mu.Lock()
		archived[task.info.ID] = task.info
		task.mu.Unlock()
	}
	history := make([]Info, 0, len(archived))
	for _, task := range archived {
		s.attachDocument(&task)
		task.Activity = nil
		task.LiveActivity = ""
		task.Feedback = nil
		task.SavedDiff = nil
		task.Result = nil
		task.AutomaticRevisions = nil
		task.CheckResults = slices.Clone(task.CheckResults)
		for i := range task.CheckResults {
			task.CheckResults[i].Result.Output = ""
		}
		if task.Build != nil {
			result := *task.Build
			result.Output = ""
			task.Build = &result
		}
		if task.Verification != nil {
			result := *task.Verification
			result.Output = ""
			task.Verification = &result
		}
		history = append(history, task)
	}
	slices.SortFunc(history, func(a, b Info) int {
		if a.CreatedAt == b.CreatedAt {
			return strings.Compare(a.ID, b.ID)
		}
		if a.CreatedAt > b.CreatedAt {
			return -1
		}
		return 1
	})
	return history, err
}

func (s *Service) Task(projectID, id string) (Info, error) {
	if !validID(id) {
		return Info{}, ErrUnknownGoal
	}
	if task, err := s.lookup(id); err == nil {
		task.mu.Lock()
		defer task.mu.Unlock()
		if task.info.ProjectID == projectID {
			info := task.info
			s.attachDocument(&info)
			return info, nil
		}
		return Info{}, ErrUnknownGoal
	}
	return s.readTask(projectID, id)
}

func (s *Service) readTask(projectID, id string) (Info, error) {
	data, err := os.ReadFile(filepath.Join(s.archive(projectID), id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return Info{}, ErrUnknownGoal
	}
	if err != nil {
		return Info{}, err
	}
	var info Info
	if err := json.Unmarshal(data, &info); err != nil {
		return Info{}, err
	}
	if info.ID != id || info.ProjectID != projectID {
		return Info{}, ErrUnknownGoal
	}
	if info.Kind == "" {
		info.Kind = Development
	}
	s.attachDocument(&info)
	return info, nil
}

func validID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil && strings.ToLower(id) == id
}
