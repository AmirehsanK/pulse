package checks_test

import (
	"encoding/json"
	"os"
	"testing"

	checks "github.com/AmirehsanK/pulse/contracts/checks/v1"
	"github.com/AmirehsanK/pulse/internal/monitor"
)

func TestWireRoundTrip(t *testing.T) {
	data, err := os.ReadFile("request.example.json")
	if err != nil {
		t.Fatal(err)
	}
	req, err := checks.DecodeRequest(data)
	if err != nil {
		t.Fatal(err)
	}
	req.JobID = 9223372036854775807
	body, err := json.Marshal(checks.NewRequest(req.Lease))
	if err != nil {
		t.Fatal(err)
	}
	job, err := checks.DecodeRequest(body)
	if err != nil || job.JobID != req.JobID {
		t.Fatal("lost job precision")
	}
	result := job.Observation(monitor.Result{Outcome: "timeout", LatencyMS: new(int32(5000))})
	body, err = json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	got, err := checks.DecodeResult(body)
	if err != nil || got.RequestID != job.ID || got.LeaseToken != job.LeaseToken || got.Outcome != "timeout" {
		t.Fatal("invalid observation")
	}
	if _, err = checks.DecodeRequest(body); err == nil {
		t.Fatal("accepted result as request")
	}
	job.Config.TimeoutSeconds = job.Config.IntervalSeconds
	body, _ = json.Marshal(job)
	if _, err = checks.DecodeRequest(body); err == nil {
		t.Fatal("accepted invalid interval")
	}
}
