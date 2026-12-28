package api

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

func (s server) claim(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	lease, err := s.store.ClaimCheck(r.Context())
	if errors.Is(err, pgx.ErrNoRows) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lease)
}
