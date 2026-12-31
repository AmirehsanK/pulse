package checks_test

import (
	"encoding/json"
	"maps"
	"os"
	"testing"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

func example(t *testing.T, kind string) map[string]any {
	t.Helper()
	f, err := os.Open(kind + ".example.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	value, err := jsonschema.UnmarshalJSON(f)
	if err != nil {
		t.Fatal(err)
	}
	return value.(map[string]any)
}

func schema(t *testing.T, kind string) *jsonschema.Schema {
	t.Helper()
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	s, err := c.Compile(kind + ".schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestExamples(t *testing.T) {
	request, result := example(t, "request"), example(t, "result")
	for kind, msg := range map[string]map[string]any{"request": request, "result": result} {
		if err := schema(t, kind).Validate(msg); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"monitor_id", "job_id", "scheduled_at", "lease_token"} {
		if request[key] != result[key] {
			t.Errorf("result changed %s", key)
		}
	}
	if result["request_event_id"] != request["event_id"] || result["event_id"] == request["event_id"] {
		t.Error("result must reference the request and have its own identity")
	}
	// The existing API types must still read the lease and submission fields.
	var lease monitor.Lease
	var submission monitor.Submission
	for file, dest := range map[string]any{"request.example.json": &lease, "result.example.json": &submission} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, dest); err != nil {
			t.Fatal(err)
		}
	}
	if lease.JobID != 42 || lease.MonitorID == "" || !lease.ScheduledAt.Before(lease.LeaseExpiresAt) ||
		lease.Config.TimeoutSeconds >= lease.Config.IntervalSeconds || lease.LeaseToken != submission.LeaseToken {
		t.Fatal("incompatible lease")
	}
	if err := submission.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestEnvelope(t *testing.T) {
	for kind, other := range map[string]string{"request": "result", "result": "request"} {
		s, msg := schema(t, kind), example(t, kind)
		if s.Validate(example(t, other)) == nil {
			t.Errorf("%s accepted %s", kind, other)
		}
		required := []string{"type", "schema_version", "event_id", "emitted_at", "job_id", "monitor_id", "scheduled_at", "lease_token"}
		if kind == "request" {
			required = append(required, "config", "lease_expires_at")
		} else {
			required = append(required, "outcome", "request_event_id", "finished_at")
		}
		for _, key := range required {
			bad := maps.Clone(msg)
			delete(bad, key)
			if s.Validate(bad) == nil {
				t.Errorf("%s accepted missing %s", kind, key)
			}
		}
		for key, value := range map[string]any{
			"type": "check." + other, "schema_version": 2, "event_id": "invalid",
			"emitted_at": "2026-02-30T00:00:00Z", "scheduled_at": "2026-01-01T01:00:00+01:00",
			"monitor_id": 123, "lease_token": nil, "unknown": true,
		} {
			bad := maps.Clone(msg)
			bad[key] = value
			if s.Validate(bad) == nil {
				t.Errorf("%s accepted invalid %s", kind, key)
			}
		}
		for _, id := range []any{0, -1, 1.5, "42", json.Number("9223372036854775808")} {
			msg["job_id"] = id
			if s.Validate(msg) == nil {
				t.Errorf("%s accepted job_id %v", kind, id)
			}
		}
	}
}

func TestRequest(t *testing.T) {
	s, msg := schema(t, "request"), example(t, "request")
	for key, value := range map[string]any{
		"name": " ", "url": "file:///etc/hosts", "interval_seconds": 1,
		"timeout_seconds": 0, "failure_threshold": -1, "expected_status": 600, "unexpected": true,
	} {
		bad := maps.Clone(msg)
		config := maps.Clone(msg["config"].(map[string]any))
		config[key] = value
		bad["config"] = config
		if s.Validate(bad) == nil {
			t.Errorf("accepted invalid %s", key)
		}
	}
	config := msg["config"].(map[string]any)
	for _, url := range []string{"https://user:pass@example.com/", "http://example.com/#frag"} {
		config["url"] = url
		if s.Validate(msg) == nil {
			t.Error("accepted credentials or a fragment in URL")
		}
	}
}

func TestResult(t *testing.T) {
	s := schema(t, "result")
	for _, tc := range []struct {
		outcome         string
		status, message any
		valid           bool
	}{
		{"success", 200, nil, true}, {"failure", 503, nil, true},
		{"failure", nil, "HTTP request failed", true}, {"timeout", nil, nil, true},
		{"success", nil, nil, false}, {"success", 200, "unexpected", false},
		{"failure", nil, nil, false}, {"failure", nil, " ", false},
		{"timeout", 504, nil, false}, {"unknown", nil, nil, false},
	} {
		msg := example(t, "result")
		msg["outcome"], msg["http_status"], msg["error_message"] = tc.outcome, tc.status, tc.message
		data, err := json.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		var observation monitor.Result
		if err := json.Unmarshal(data, &observation); err != nil {
			t.Fatal(err)
		}
		if (observation.Validate() == nil) != tc.valid {
			t.Errorf("monitor.Result disagrees with %+v", tc)
		}
		if err := s.Validate(msg); (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc, err)
		}
	}
	for key, value := range map[string]any{"finished_at": nil, "latency_ms": -1, "request_event_id": "bad", "status": "down"} {
		msg := example(t, "result")
		msg[key] = value
		if s.Validate(msg) == nil {
			t.Errorf("accepted invalid %s", key)
		}
	}
}
