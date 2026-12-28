package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/postgres"
)

func (s server) result(w http.ResponseWriter, r *http.Request) {
	job, err := strconv.ParseInt(r.PathValue("job"), 10, 64)
	if err != nil || job <= 0 {
		writeError(w, 400, "expected a positive job ID")
		return
	}
	var body struct {
		LeaseToken string `json:"lease_token"`
		monitor.Result
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || !uuid.MatchString(body.LeaseToken) {
		writeError(w, 400, "expected one JSON result with a UUID lease_token")
		return
	}
	if err := body.Validate(); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	err = s.store.RecordResult(r.Context(), job, body.LeaseToken, body.Result)
	switch {
	case errors.Is(err, postgres.ErrStaleLease):
		writeError(w, 409, "inactive lease or conflicting result")
	case errors.Is(err, postgres.ErrOutcomeMismatch):
		writeError(w, 400, err.Error())
	case err != nil:
		fail(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s server) incidents(w http.ResponseWriter, r *http.Request) {
	id := monitorID(w, r)
	if id == "" {
		return
	}
	history, err := s.store.Incidents(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, history)
}
