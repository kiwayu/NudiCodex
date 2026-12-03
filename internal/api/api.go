// Package api serves the HTTP API described in api/openapi.yaml.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/kiwayu/nudicodex/internal/store"
)

// Limits on the species list, as published in the spec.
const (
	defaultLimit = 50
	maxLimit     = 200
)

var regionID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type server struct {
	store *store.Store
	log   *slog.Logger
}

// New returns the API's handler.
func New(st *store.Store, log *slog.Logger) http.Handler {
	s := &server{store: st, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /v1/regions", s.listRegions)
	mux.HandleFunc("GET /v1/species", s.listSpecies)
	mux.HandleFunc("GET /v1/species/{slug}", s.getSpecies)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.problem(w, r, http.StatusNotFound, "no such resource")
	})
	return s.observe(mux)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	s.json(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		s.log.WarnContext(r.Context(), "not ready", "error", err)
		s.problem(w, r, http.StatusServiceUnavailable, "the database is not answering")
		return
	}
	s.json(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) listRegions(w http.ResponseWriter, r *http.Request) {
	regions, err := s.store.ListRegions(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.json(w, r, http.StatusOK, map[string]any{"items": regions})
}

func (s *server) listSpecies(w http.ResponseWriter, r *http.Request) {
	params, err := listParams(r)
	if err != nil {
		s.problem(w, r, http.StatusBadRequest, err.Error())
		return
	}
	page, err := s.store.ListSpecies(r.Context(), params)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.json(w, r, http.StatusOK, page)
}

// listParams reads and checks the query of a species list request.
func listParams(r *http.Request) (store.ListParams, error) {
	q := r.URL.Query()
	p := store.ListParams{Region: q.Get("region"), Limit: defaultLimit}
	if p.Region != "" && (len(p.Region) > 64 || !regionID.MatchString(p.Region)) {
		return p, errors.New("region must be a region id, such as coral-triangle")
	}
	if v := q.Get("after"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return p, errors.New("after must be a whole number, 0 or more")
		}
		p.After = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			return p, fmt.Errorf("limit must be a whole number from 1 to %d", maxLimit)
		}
		p.Limit = n
	}
	return p, nil
}

func (s *server) getSpecies(w http.ResponseWriter, r *http.Request) {
	species, err := s.store.GetSpecies(r.Context(), r.PathValue("slug"))
	if errors.Is(err, store.ErrNotFound) {
		s.problem(w, r, http.StatusNotFound, "no species has that slug")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.json(w, r, http.StatusOK, species)
}

func (s *server) json(w http.ResponseWriter, r *http.Request, status int, body any) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.log.WarnContext(r.Context(), "write response", "error", err)
	}
}

// problem writes an RFC 9457 error body.
func (s *server) problem(w http.ResponseWriter, r *http.Request, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	s.json(w, r, status, map[string]any{"title": http.StatusText(status), "status": status, "detail": detail})
}

// fail logs an unexpected error and answers 500 without leaking it.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	s.log.ErrorContext(r.Context(), "request failed", "error", err, "request_id", w.Header().Get("X-Request-Id"))
	s.problem(w, r, http.StatusInternalServerError, "something went wrong on our side")
}

// statusRecorder remembers the status a handler wrote.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// observe gives each request an id, logs it when it ends, and turns a panic
// into a 500 instead of a dropped connection.
func (s *server) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := make([]byte, 8)
		_, _ = rand.Read(id)
		requestID := hex.EncodeToString(id)
		w.Header().Set("X-Request-Id", requestID)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if p := recover(); p != nil {
				s.log.ErrorContext(r.Context(), "panic", "panic", p, "request_id", requestID)
				s.problem(rec, r, http.StatusInternalServerError, "something went wrong on our side")
			}
			s.log.InfoContext(r.Context(), "request",
				"method", r.Method, "path", r.URL.Path, "status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(), "request_id", requestID)
		}()
		next.ServeHTTP(rec, r)
	})
}
