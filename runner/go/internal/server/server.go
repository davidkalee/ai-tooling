// Package server answers the HTTP requests that AgentCore Runtime makes.
package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime/debug"
	"sync/atomic"

	"github.com/davidkalee/ai-tooling/runner/go/internal/gitrepo"
)

const maxBodyBytes = 64 << 10

// Job is the work an invocation starts.
type Job func(context.Context, gitrepo.Name) error

// server answers the two endpoints AgentCore Runtime calls: POST /invocations
// to start work and GET /ping to ask how the container is doing.
//
// A synchronous AgentCore request times out after 15 minutes, so an invocation
// replies as soon as the job starts. /ping then reports HealthyBusy, which
// keeps the session alive until the job ends.
type server struct {
	// ctx outlives any one request. It's cancelled when the server shuts down.
	ctx context.Context
	job Job
	// busy is true during a job. AgentCore gives each session its own
	// container, and a session runs one job at a time.
	busy atomic.Bool
}

// NewHandler returns a handler that runs job for each invocation. Cancelling
// ctx tells a running job to stop.
func NewHandler(ctx context.Context, job Job) http.Handler {
	s := &server{ctx: ctx, job: job}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", s.ping)
	mux.HandleFunc("POST /invocations", s.invoke)
	return mux
}

func (s *server) ping(w http.ResponseWriter, _ *http.Request) {
	status := "Healthy"
	if s.busy.Load() {
		status = "HealthyBusy"
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": status})
}

func (s *server) invoke(w http.ResponseWriter, r *http.Request) {
	invocation, err := decodeInvocation(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if !s.busy.CompareAndSwap(false, true) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "a job is already running in this session"})
		return
	}
	go s.run(invocation.Repo)
	writeJSON(w, http.StatusOK, map[string]any{"status": "started", "repo": invocation.Repo})
}

func (s *server) run(repo gitrepo.Name) {
	log := slog.With("repo", repo.String())
	defer s.busy.Store(false)
	// A panic in a goroutine would otherwise end the whole process.
	defer func() {
		if cause := recover(); cause != nil {
			log.Error("job panicked", "cause", cause, "stack", string(debug.Stack()))
		}
	}()

	log.Info("job started")
	if err := s.job(s.ctx, repo); err != nil {
		log.Error("job failed", "error", err)
		return
	}
	log.Info("job finished")
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("could not write the response", "error", err)
	}
}
