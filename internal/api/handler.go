package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/postgres"
	"github.com/AmirehsanK/pulse/internal/target"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var uuid = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type server struct {
	store   postgres.Store
	allowed target.Origins
}

// NewHandler keeps the health probe available even without database settings.
func NewHandler(db *pgxpool.Pool, allowed target.Origins) http.Handler {
	return newHandler(db, allowed, nil)
}

// NewDistributedHandler keeps the notification endpoints but disables HTTP
// check claims and submissions when RabbitMQ owns check delivery.
func NewDistributedHandler(db *pgxpool.Pool, allowed target.Origins, sessions SessionStatus) http.Handler {
	if sessions == nil {
		panic("distributed checks require session status")
	}
	return newHandler(db, allowed, sessions)
}

func newHandler(db *pgxpool.Pool, allowed target.Origins, sessions SessionStatus) http.Handler {
	s := server{postgres.Store{DB: db}, allowed}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/system/status", s.systemStatus(sessions))
	if db == nil {
		unavailable := func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, 503, "monitor database is not configured")
		}
		mux.HandleFunc("/api/v1/monitors", unavailable)
		mux.HandleFunc("/api/v1/monitors/", unavailable)
		mux.HandleFunc("POST /internal/v1/checks/claim", unavailable)
		mux.HandleFunc("POST /internal/v1/checks/{job}/result", unavailable)
		mux.HandleFunc("POST /internal/v1/notifications/claim", unavailable)
		mux.HandleFunc("POST /internal/v1/notifications/{id}/result", unavailable)
		return mux
	}
	if sessions == nil {
		mux.HandleFunc("POST /internal/v1/checks/claim", s.claim)
		mux.HandleFunc("POST /internal/v1/checks/{job}/result", s.result)
	}
	mux.HandleFunc("POST /internal/v1/notifications/claim", s.claimNotification)
	mux.HandleFunc("POST /internal/v1/notifications/{id}/result", s.reportNotification)
	mux.HandleFunc("POST /api/v1/monitors", s.create)
	mux.HandleFunc("GET /api/v1/monitors", s.list)
	mux.HandleFunc("GET /api/v1/monitors/{id}", s.get)
	mux.HandleFunc("PATCH /api/v1/monitors/{id}", s.patch)
	mux.HandleFunc("DELETE /api/v1/monitors/{id}", s.delete)
	mux.HandleFunc("POST /api/v1/monitors/{id}/pause", s.setPaused(true))
	mux.HandleFunc("POST /api/v1/monitors/{id}/resume", s.setPaused(false))
	mux.HandleFunc("GET /api/v1/monitors/{id}/checks", s.history)
	mux.HandleFunc("GET /api/v1/monitors/{id}/incidents", s.incidents)
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, message string) {
	writeJSON(w, code, map[string]string{"error": message})
}

func fail(w http.ResponseWriter, err error) {
	var bad invalid
	switch {
	case errors.As(err, &bad):
		writeError(w, 400, bad.Error())
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, 404, "monitor not found")
	default:
		log.Printf("monitor operation failed (%T)", err)
		writeError(w, 500, "monitor operation failed")
	}
}

func monitorID(w http.ResponseWriter, r *http.Request) string {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		writeError(w, 400, "expected a UUID monitor ID")
		return ""
	}
	return id
}

func (s server) create(w http.ResponseWriter, r *http.Request) {
	apply, err := readConfig(w, r, s.allowed)
	if err != nil {
		fail(w, err)
		return
	}
	c := monitor.DefaultConfig()
	if err := apply(&c); err != nil {
		fail(w, err)
		return
	}
	m, err := s.store.Create(r.Context(), c)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Location", "/api/v1/monitors/"+m.ID)
	writeJSON(w, 201, m)
}

func (s server) list(w http.ResponseWriter, r *http.Request) {
	monitors, err := s.store.List(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, monitors)
}

func (s server) get(w http.ResponseWriter, r *http.Request) {
	id := monitorID(w, r)
	if id == "" {
		return
	}
	m, err := s.store.Get(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, m)
}

func (s server) patch(w http.ResponseWriter, r *http.Request) {
	id := monitorID(w, r)
	if id == "" {
		return
	}
	apply, err := readConfig(w, r, s.allowed)
	if err != nil {
		fail(w, err)
		return
	}
	m, err := s.store.Edit(r.Context(), id, apply)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, m)
}

func (s server) setPaused(paused bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := monitorID(w, r)
		if id == "" {
			return
		}
		m, err := s.store.SetPaused(r.Context(), id, paused)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, m)
	}
}

func (s server) delete(w http.ResponseWriter, r *http.Request) {
	id := monitorID(w, r)
	if id == "" {
		return
	}
	if err := s.store.Delete(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}

type historyPage struct {
	Checks     []monitor.Check `json:"checks"`
	NextBefore *int64          `json:"next_before"`
}

func (s server) history(w http.ResponseWriter, r *http.Request) {
	id := monitorID(w, r)
	if id == "" {
		return
	}
	q := r.URL.Query()
	limit := 50
	var before *int64
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 || n > 100 {
			writeError(w, 400, "limit must be between 1 and 100")
			return
		}
		limit = n
	}
	if q.Has("before") {
		n, err := strconv.ParseInt(q.Get("before"), 10, 64)
		if err != nil || n < 1 {
			writeError(w, 400, "before must be a positive job ID")
			return
		}
		before = &n
	}
	checks, err := s.store.History(r.Context(), id, before, limit+1)
	if err != nil {
		fail(w, err)
		return
	}
	page := historyPage{Checks: checks}
	if len(checks) > limit {
		page.NextBefore = &checks[limit-1].JobID
		page.Checks = checks[:limit]
	}
	writeJSON(w, 200, page)
}
