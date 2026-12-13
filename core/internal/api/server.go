package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os/exec"

	"trama/core/internal/analysis"
	"trama/core/internal/goal"
	"trama/core/internal/projectdata"
	"trama/core/internal/repository"
)

type server struct {
	repositories *repository.Service
	goals        *goal.Service
	dataRoot     string
}

type Handler struct {
	http.Handler
	goals *goal.Service
}

func New(token, dataRoot string) *Handler {
	return newHandler(token, goal.DemoRunner{}, dataRoot)
}

func newHandler(token string, runner goal.Runner, dataRoot string) *Handler {
	s := server{repositories: repository.NewService(), goals: goal.New(runner, dataRoot), dataRoot: dataRoot}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/projects/open", s.openProject)
	mux.HandleFunc("GET /v1/projects/{id}", s.project)
	mux.HandleFunc("GET /v1/projects/{id}/files", s.readFile)
	mux.HandleFunc("PUT /v1/projects/{id}/files", s.saveFile)
	mux.HandleFunc("GET /v1/projects/{id}/tasks/{task}", s.task)
	mux.HandleFunc("GET /v1/projects/{id}/commits/{commit}/diff", s.commitDiff)
	mux.HandleFunc("GET /v1/projects/{id}/proposals/{proposal}/diff", s.branchDiff)
	mux.HandleFunc("POST /v1/projects/{id}/proposals/{proposal}/merge", s.mergeBranch)
	mux.HandleFunc("POST /v1/projects/{id}/proposals/{proposal}/restore", s.restoreBranch)
	mux.HandleFunc("POST /v1/goals", s.startGoal)
	mux.HandleFunc("GET /v1/agents", s.agents)
	mux.HandleFunc("POST /v1/goals/{id}/cancel", s.cancelGoal)
	mux.HandleFunc("GET /v1/goals/{id}/diff", s.reviewGoal)
	mux.HandleFunc("POST /v1/goals/{id}/accept", s.acceptGoal)
	mux.HandleFunc("POST /v1/goals/{id}/discard", s.discardGoal)
	mux.HandleFunc("POST /v1/goals/{id}/verify", s.verifyGoal)
	authenticated := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			problem(w, http.StatusUnauthorized, "La sessione locale non è autorizzata.")
			return
		}
		mux.ServeHTTP(w, r)
	})
	return &Handler{Handler: authenticated, goals: s.goals}
}

func (h *Handler) Close() { h.goals.Close() }

func (s server) openProject(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Path string `json:"path"`
	}
	if !decode(w, r, 64*1024, &request) {
		return
	}
	project, err := s.repositories.Open(r.Context(), request.Path)
	if err != nil {
		respond(w, nil, err)
		return
	}
	opened, err := s.repositories.Project(project.ID)
	if err != nil {
		respond(w, nil, err)
		return
	}
	s.writeProject(w, opened, project)
}

func (s server) project(w http.ResponseWriter, r *http.Request) {
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	snapshot, err := project.Snapshot(r.Context())
	if err != nil {
		respond(w, nil, err)
		return
	}
	s.writeProject(w, project, snapshot)
}

type projectResponse struct {
	repository.Snapshot
	ActiveGoal *goal.Info       `json:"activeGoal,omitempty"`
	Analysis   *analysis.Report `json:"analysis,omitempty"`
	Tasks      []goal.Info      `json:"tasks"`
	Warnings   []string         `json:"warnings,omitempty"`
}

func (s server) writeProject(w http.ResponseWriter, project *repository.Project, snapshot repository.Snapshot) {
	response := projectResponse{Snapshot: snapshot, ActiveGoal: s.goals.Active(project)}
	report, err := analysis.Load(projectdata.Directory(s.dataRoot, project.ID()), project, snapshot)
	if err == nil {
		response.Analysis = &report
	} else {
		log.Printf("analisi del progetto: %v", err)
		response.Warnings = append(response.Warnings, "L’analisi Markdown non è disponibile nella cartella dati di Trama.")
	}
	response.Tasks, err = s.goals.History(project.ID())
	if err != nil {
		log.Printf("lettura archivio task: %v", err)
		response.Warnings = append(response.Warnings, "Alcuni task non sono disponibili nell’archivio locale.")
	}
	branches := make(map[string]repository.ProposalBranch, len(snapshot.Proposals))
	for _, proposal := range snapshot.Proposals {
		branches[proposal.ID] = proposal
	}
	for i, task := range response.Tasks {
		if proposal, exists := branches[task.ID]; exists && (task.Commit != "" || task.State == "interrupted") {
			response.Tasks[i].ApplyProposal(proposal)
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (s server) readFile(w http.ResponseWriter, r *http.Request) {
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	document, err := project.ReadFile(r.URL.Query().Get("path"))
	respond(w, document, err)
}

func (s server) saveFile(w http.ResponseWriter, r *http.Request) {
	project, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	var request struct {
		Content *string `json:"content"`
		Version string  `json:"version"`
	}
	if !decode(w, r, 6*repository.MaxFileBytes+1024, &request) {
		return
	}
	if request.Content == nil || request.Version == "" {
		problem(w, http.StatusBadRequest, "Il contenuto e la versione del file sono obbligatori.")
		return
	}
	document, err := project.SaveFile(r.URL.Query().Get("path"), request.Version, *request.Content)
	respond(w, document, err)
}

func decode[T any](w http.ResponseWriter, r *http.Request, maxBytes int64, value *T) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(value)
	if err == nil {
		err = decoder.Decode(new(any))
		if errors.Is(err, io.EOF) {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		problem(w, http.StatusRequestEntityTooLarge, "La richiesta supera la dimensione consentita.")
	} else {
		problem(w, http.StatusBadRequest, "La richiesta JSON non è valida.")
	}
	return false
}

func respond(w http.ResponseWriter, value any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, value)
		return
	}
	switch {
	case errors.Is(err, repository.ErrInvalidPath):
		problem(w, http.StatusBadRequest, "Il percorso non è valido.")
	case errors.Is(err, repository.ErrNotRepository):
		problem(w, http.StatusUnprocessableEntity, "La cartella scelta non è una copia di lavoro Git accessibile.")
	case errors.Is(err, exec.ErrNotFound):
		problem(w, http.StatusServiceUnavailable, "Git non è disponibile. Installa Git per aprire un progetto.")
	case errors.Is(err, repository.ErrUnknownProject):
		problem(w, http.StatusNotFound, "Riapri il progetto per continuare.")
	case errors.Is(err, fs.ErrNotExist):
		problem(w, http.StatusNotFound, "Il file o la cartella non esiste più.")
	case errors.Is(err, fs.ErrPermission):
		problem(w, http.StatusForbidden, "Trama non ha accesso al file o alla cartella.")
	case errors.Is(err, repository.ErrUnsupportedFile):
		problem(w, http.StatusUnprocessableEntity, "L’editor supporta file testuali UTF-8 regolari.")
	case errors.Is(err, repository.ErrFileTooLarge):
		problem(w, http.StatusRequestEntityTooLarge, "L’editor supporta file fino a 2 MiB.")
	case errors.Is(err, repository.ErrFileChanged):
		problem(w, http.StatusConflict, "Il file è cambiato su disco. Copia le tue modifiche prima di ricaricarlo.")
	case errors.Is(err, goal.ErrInvalidPrompt):
		problem(w, http.StatusBadRequest, "Scrivi un obiettivo di massimo 4096 byte.")
	case errors.Is(err, goal.ErrInvalidCommand):
		problem(w, http.StatusBadRequest, "Indica un comando di test di massimo 4096 byte.")
	case errors.Is(err, goal.ErrConfirmTests):
		problem(w, http.StatusConflict, "Conferma l’accettazione della proposta con test non superati.")
	case errors.Is(err, goal.ErrUnknownGoal):
		problem(w, http.StatusNotFound, "L’obiettivo non è disponibile in questa sessione.")
	case errors.Is(err, goal.ErrActiveGoal):
		problem(w, http.StatusConflict, "Il repository ha già una proposta aperta. Riapri la copia di lavoro da cui l’hai avviata.")
	case errors.Is(err, goal.ErrClosedGoal):
		problem(w, http.StatusConflict, "La proposta è già chiusa.")
	case errors.Is(err, goal.ErrGoalRunning):
		problem(w, http.StatusConflict, "La revisione sarà disponibile quando l’agente avrà terminato.")
	case errors.Is(err, goal.ErrUnknownAgent):
		problem(w, http.StatusBadRequest, "L’agente selezionato non è disponibile.")
	case errors.Is(err, goal.ErrCodexUnavailable):
		problem(w, http.StatusServiceUnavailable, "CLI di Codex non trovata. Installa Codex o indica il percorso con TRAMA_CODEX_PATH.")
	case errors.Is(err, goal.ErrServiceClosed):
		problem(w, http.StatusServiceUnavailable, "Il servizio locale si sta chiudendo.")
	case errors.Is(err, goal.ErrReviewNeeded):
		problem(w, http.StatusConflict, "Ricarica la revisione e verifica che ci siano modifiche da integrare.")
	case errors.Is(err, repository.ErrDirtyProject):
		problem(w, http.StatusConflict, "Il repository ha modifiche locali. Porta il ramo a uno stato pulito e riprova.")
	case errors.Is(err, repository.ErrGitOperation):
		problem(w, http.StatusConflict, "Completa l’operazione Git in corso nel repository prima di riprovare.")
	case errors.Is(err, repository.ErrBranchRequired):
		problem(w, http.StatusUnprocessableEntity, "Apri un ramo Git con almeno un commit per avviare un obiettivo.")
	case errors.Is(err, repository.ErrBaseChanged):
		problem(w, http.StatusConflict, "La base o il ramo di destinazione è cambiato. Le modifiche della proposta sono ancora disponibili.")
	case errors.Is(err, repository.ErrUnknownProposal):
		problem(w, http.StatusNotFound, "Il branch della proposta non è disponibile in questo repository.")
	case errors.Is(err, repository.ErrUnknownCommit):
		problem(w, http.StatusNotFound, "Il commit non è disponibile in questo repository.")
	case errors.Is(err, repository.ErrProposalRef):
		problem(w, http.StatusConflict, "Il nome del branch è occupato, oppure il branch è stato rimosso o modificato dopo la revisione.")
	case errors.Is(err, repository.ErrTargetBranch):
		problem(w, http.StatusConflict, "Apri il ramo di destinazione della proposta prima di eseguire il merge.")
	case errors.Is(err, repository.ErrMergeConflict):
		problem(w, http.StatusConflict, "Il merge ha conflitti. Il ramo di destinazione è rimasto intatto e la proposta è ancora disponibile.")
	case errors.Is(err, repository.ErrProposalChanged):
		problem(w, http.StatusConflict, "La proposta è cambiata. Ricarica il diff prima di accettarla.")
	case errors.Is(err, repository.ErrWorktreeChanged):
		problem(w, http.StatusConflict, "La copia di lavoro temporanea è cambiata in Git. La proposta non può essere integrata.")
	case errors.Is(err, repository.ErrProposalTooLarge):
		problem(w, http.StatusRequestEntityTooLarge, "La proposta supera il limite di revisione di 2 MiB.")
	case errors.Is(err, repository.ErrUnreadableDiff):
		problem(w, http.StatusUnprocessableEntity, "La proposta contiene un percorso o un diff che Trama non può mostrare.")
	case errors.Is(err, repository.ErrGitIdentity):
		problem(w, http.StatusConflict, "Configura nome ed email in Git per creare il commit della proposta.")
	case errors.Is(err, repository.ErrIntegration):
		problem(w, http.StatusConflict, "Git ha rifiutato il merge. Il branch della proposta è ancora disponibile.")
	default:
		log.Printf("richiesta locale: %v", err)
		problem(w, http.StatusInternalServerError, "L’operazione sul progetto non è riuscita.")
	}
}

type errorResponse struct {
	Message string `json:"message"`
}

func problem(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Message: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("risposta locale: %v", err)
	}
}
