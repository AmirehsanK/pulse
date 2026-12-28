package monitor

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Result contains worker observations only. PostgreSQL supplies the observation
// time and the job identifies the monitor.
type Result struct {
	Outcome      string  `json:"outcome"`
	HTTPStatus   *int    `json:"http_status"`
	LatencyMS    *int32  `json:"latency_ms"`
	ErrorMessage *string `json:"error_message"`
}

func (r Result) Validate() error {
	if r.HTTPStatus != nil && (*r.HTTPStatus < 100 || *r.HTTPStatus > 599) {
		return errors.New("http_status must be between 100 and 599")
	}
	if r.LatencyMS != nil && *r.LatencyMS < 0 {
		return errors.New("latency_ms must be nonnegative")
	}
	if r.ErrorMessage != nil && (strings.TrimSpace(*r.ErrorMessage) == "" || strings.ContainsRune(*r.ErrorMessage, 0)) {
		return errors.New("invalid error_message")
	}
	switch r.Outcome {
	case "success":
		if r.HTTPStatus == nil || r.ErrorMessage != nil {
			return errors.New("success requires http_status and no error_message")
		}
	case "failure":
		if r.HTTPStatus == nil && r.ErrorMessage == nil {
			return errors.New("failure requires http_status or error_message")
		}
	case "timeout":
		if r.HTTPStatus != nil {
			return errors.New("timeout cannot have an HTTP status")
		}
	default:
		return errors.New("outcome must be success, failure or timeout")
	}
	return nil
}

func (r Result) Observation() Outcome {
	switch r.Outcome {
	case "success":
		return Success
	case "failure":
		return Failure
	case "timeout":
		return Timeout
	default:
		return Missing
	}
}

func (r Result) Reason() string {
	if r.Outcome == "timeout" {
		return "Request timed out"
	}
	if r.HTTPStatus != nil {
		return fmt.Sprintf("HTTP %d", *r.HTTPStatus)
	}
	return "Request failed"
}

type Incident struct {
	ID             string     `json:"id"`
	MonitorID      string     `json:"monitor_id"`
	FirstFailureAt time.Time  `json:"first_failure_at"`
	OpenedAt       time.Time  `json:"opened_at"`
	ResolvedAt     *time.Time `json:"resolved_at"`
	Reason         string     `json:"reason"`
}

// Submission binds an observation to the lease that produced it.
type Submission struct {
	LeaseToken string `json:"lease_token"`
	Result
}
