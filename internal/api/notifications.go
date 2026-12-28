package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/AmirehsanK/pulse/internal/notification"
	"github.com/AmirehsanK/pulse/internal/postgres"
	"github.com/jackc/pgx/v5"
)

func (s server) claimNotification(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	c, err := s.store.ClaimNotification(r.Context())
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w.WriteHeader(http.StatusNoContent)
	case err != nil:
		fail(w, err)
	default:
		writeJSON(w, http.StatusOK, c)
	}
}

func (s server) reportNotification(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var report notification.Report
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if !uuid.MatchString(id) || d.Decode(&report) != nil || d.Decode(new(any)) != io.EOF ||
		!uuid.MatchString(report.Token) || report.RetryAfter < 0 ||
		(report.Outcome != "retry" && (report.RetryAfter != 0 || (report.Outcome != "sent" && report.Outcome != "failed"))) {
		writeError(w, 400, "invalid notification report")
		return
	}
	err := s.store.ReportNotification(r.Context(), id, report)
	switch {
	case errors.Is(err, postgres.ErrStaleLease):
		writeError(w, 409, "inactive notification lease")
	case err != nil:
		fail(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
