package api

import (
	"context"
	"net/http"

	"trama/core/internal/repository"
)

func (s server) localChanges(w http.ResponseWriter, r *http.Request) {
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	changes, err := project.LocalChanges(r.Context())
	respond(w, changes, err)
}

func (s server) localDiff(w http.ResponseWriter, r *http.Request) {
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	query := r.URL.Query()
	diff, err := project.LocalDiff(r.Context(), query.Get("path"), repository.ChangeArea(query.Get("area")))
	respond(w, diff, err)
}

func (s server) updateLocalChanges(w http.ResponseWriter, r *http.Request) {
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	var action repository.LocalAction
	if !decode(w, r, 6*repository.MaxCommitMessage+16*1024, &action) {
		return
	}
	err = project.UpdateLocalChanges(context.WithoutCancel(r.Context()), action)
	respond(w, struct{}{}, err)
}
