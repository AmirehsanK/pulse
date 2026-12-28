package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/target"
)

type invalid string

func (e invalid) Error() string { return string(e) }

// Parse the request before acquiring a database lock. Apply the fields to
// defaults for a create or to the current record for a patch.
func readConfig(w http.ResponseWriter, r *http.Request, allowed target.Origins) (func(*monitor.Config) error, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if err != nil {
		return nil, invalid("cannot read JSON body (maximum 16 KiB)")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || len(fields) == 0 {
		return nil, invalid("expected a non-empty JSON object")
	}
	for key, value := range fields {
		switch key {
		case "name", "url", "interval_seconds", "timeout_seconds", "expected_status", "failure_threshold":
		default:
			return nil, invalid("unknown configuration field")
		}
		if bytes.Equal(value, []byte("null")) {
			return nil, invalid("configuration fields cannot be null")
		}
	}
	return func(c *monitor.Config) error {
		if json.Unmarshal(body, c) != nil {
			return invalid("invalid configuration field type")
		}
		c.Name = strings.TrimSpace(c.Name)
		if c.Name == "" || strings.ContainsRune(c.Name, 0) {
			return invalid("name is required and cannot contain NUL")
		}
		if err := allowed.Validate(c.URL); err != nil {
			return invalid(err.Error())
		}
		if c.IntervalSeconds <= 0 || c.TimeoutSeconds <= 0 || c.TimeoutSeconds >= c.IntervalSeconds {
			return invalid("interval_seconds and timeout_seconds must be positive with timeout shorter than interval")
		}
		if c.FailureThreshold <= 0 {
			return invalid("failure_threshold must be positive")
		}
		if c.ExpectedStatus < 100 || c.ExpectedStatus > 599 {
			return invalid("expected_status must be between 100 and 599")
		}
		return nil
	}, nil
}
