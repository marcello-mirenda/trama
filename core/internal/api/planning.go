package api

import (
	"net/http"

	"trama/core/internal/goal"
)

func (s server) createFollowUps(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Items []int `json:"items"`
	}
	if !decode(w, r, 4096, &request) {
		return
	}
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	created, err := s.goals.CreateFollowUps(project.ID(), r.PathValue("task"), request.Items)
	respond(w, created, err)
}

func (s server) savePlanned(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Prompt    string                  `json:"prompt"`
		AgentID   string                  `json:"agentId"`
		SkillID   string                  `json:"skillId"`
		Execution *goal.ExecutionSettings `json:"execution"`
	}
	if !decode(w, r, 32*1024, &request) {
		return
	}
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	updated, err := s.goals.SavePlanned(project.ID(), r.PathValue("task"), request.Prompt, request.AgentID, request.SkillID, request.Execution)
	respond(w, updated, err)
}

func (s server) discardPlanned(w http.ResponseWriter, r *http.Request) {
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	updated, err := s.goals.DiscardPlanned(project.ID(), r.PathValue("task"))
	respond(w, updated, err)
}

func (s server) restorePlanned(w http.ResponseWriter, r *http.Request) {
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	updated, err := s.goals.RestorePlanned(project.ID(), r.PathValue("task"))
	respond(w, updated, err)
}
