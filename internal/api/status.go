package api

import (
	"context"
	"net/http"
	"time"
)

// SessionStatus reads local session state without a broker round trip.
type SessionStatus func() (publisher, consumer bool)

type systemStatus struct {
	SampledAt time.Time `json:"sampled_at"`
	Transport string    `json:"transport"`
	Database  string    `json:"database"`
	Publisher string    `json:"scheduler_publisher"`
	Consumer  string    `json:"result_consumer"`
	Enabled   *int64    `json:"enabled_monitors"`
	Overdue   *int64    `json:"overdue_monitors"`
	Oldest    *int64    `json:"oldest_overdue_seconds"`
}

func sessionState(connected bool) string {
	if connected {
		return "connected"
	}
	return "disconnected"
}

func (s server) systemStatus(sessions SessionStatus) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		status := systemStatus{Transport: "http", Database: "unavailable", Publisher: "not_applicable", Consumer: "not_applicable"}
		if s.store.DB != nil {
			// Include pool acquisition in the budget and leave room for the response.
			ctx, cancel := context.WithTimeout(r.Context(), time.Second)
			defer cancel()
			if fleet, err := s.store.FleetStatus(ctx); err == nil {
				status.Database = "available"
				status.Enabled = &fleet.Enabled
				status.Overdue = &fleet.Overdue
				status.Oldest = &fleet.OldestOverdueSeconds
			}
		}
		if sessions != nil {
			status.Transport = "rabbitmq"
			publisher, consumer := sessions()
			status.Publisher = sessionState(publisher)
			status.Consumer = sessionState(consumer)
		}
		status.SampledAt = time.Now().UTC()
		writeJSON(w, http.StatusOK, status)
	}
}
