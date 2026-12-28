package monitor

import "time"

// Config contains the fields clients can set when creating or editing a monitor.
type Config struct {
	Name             string `json:"name"`
	URL              string `json:"url"`
	IntervalSeconds  int32  `json:"interval_seconds"`
	TimeoutSeconds   int32  `json:"timeout_seconds"`
	ExpectedStatus   int32  `json:"expected_status"`
	FailureThreshold int32  `json:"failure_threshold"`
}

func DefaultConfig() Config {
	return Config{IntervalSeconds: 30, TimeoutSeconds: 5, ExpectedStatus: 200, FailureThreshold: 3}
}

type Record struct {
	ID string `json:"id"`
	Config
	Status              Status     `json:"status"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastCheckedAt       *time.Time `json:"last_checked_at"`
	LastHTTPStatus      *int       `json:"last_http_status"`
	LatencyMS           *int       `json:"latency_ms"`
	ActiveIncidentID    *string    `json:"active_incident_id"`
	Stale               bool       `json:"stale"`
}

type Check struct {
	JobID        int64     `json:"job_id"`
	CheckedAt    time.Time `json:"checked_at"`
	Outcome      string    `json:"outcome"`
	HTTPStatus   *int      `json:"http_status"`
	LatencyMS    *int      `json:"latency_ms"`
	ErrorMessage *string   `json:"error_message"`
}
