package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/AmirehsanK/pulse/internal/monitor"
)

type invalid string

func (e invalid) Error() string { return string(e) }

// Origins matches the entire scheme and authority, including an explicit port.
type Origins map[string]bool

func ParseOrigins(list string) (Origins, error) {
	allowed := Origins{}
	if list == "" {
		return allowed, nil
	}
	for _, s := range strings.Split(list, ",") {
		u, err := parseTarget(strings.TrimSpace(s))
		if err != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery {
			return nil, errors.New("PULSE_ALLOWED_ORIGINS requires comma-separated HTTP(S) origins without paths or credentials")
		}
		allowed[origin(u)] = true
	}
	return allowed, nil
}

func origin(u *url.URL) string { return u.Scheme + "://" + strings.ToLower(u.Host) }

func parseTarget(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		strings.ContainsAny(raw, " #\\") || strings.HasSuffix(u.Host, ":") {
		return nil, invalid("url must be an absolute HTTP(S) URL without credentials or fragments")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return nil, invalid("invalid URL port")
		}
	}
	return u, nil
}

// Parse the request before acquiring a database lock. Apply the fields to
// defaults for a create or to the current record for a patch.
func readConfig(w http.ResponseWriter, r *http.Request, allowed Origins) (func(*monitor.Config) error, error) {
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
		u, err := parseTarget(c.URL)
		if err != nil {
			return err
		}
		if !allowed[origin(u)] {
			return invalid("url origin is not allowed")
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
