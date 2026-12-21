package api

import (
	"net/http"

	"trama/core/internal/goal"
)

func (s server) supervisor(w http.ResponseWriter, r *http.Request) {
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	if r.Method == http.MethodGet {
		state, err := s.goals.Supervisor(project.ID())
		respond(w, state, err)
		return
	}
	var request goal.SupervisorRequest
	if !decode(w, r, 160*1024, &request) {
		return
	}
	state, err := s.goals.SubmitSupervisor(project, request)
	respond(w, state, err)
}
