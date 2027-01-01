// Package checks implements the v1 RabbitMQ messages using the HTTP lease
// and observation types. The schemas are embedded so validation is offline.
package checks

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"time"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	RequestKey = "check.request.v1"
	ResultKey  = "check.result.v1"
)

type Event struct {
	Version   int       `json:"schema_version"`
	Type      string    `json:"type"`
	ID        string    `json:"event_id"`
	EmittedAt time.Time `json:"emitted_at"`
}

type Request struct {
	Event
	monitor.Lease
}

type Result struct {
	Event
	RequestID   string    `json:"request_event_id"`
	JobID       int64     `json:"job_id"`
	MonitorID   string    `json:"monitor_id"`
	ScheduledAt time.Time `json:"scheduled_at"`
	FinishedAt  time.Time `json:"finished_at"`
	monitor.Submission
}

func NewRequest(l monitor.Lease) Request {
	return Request{Event: Event{1, "check.request", uuid.NewString(), time.Now().UTC()}, Lease: l}
}

func (r Request) Observation(value monitor.Result) Result {
	now := time.Now().UTC()
	return Result{
		Event:     Event{1, "check.result", uuid.NewString(), now},
		RequestID: r.ID, JobID: r.JobID, MonitorID: r.MonitorID, ScheduledAt: r.ScheduledAt, FinishedAt: now,
		Submission: monitor.Submission{LeaseToken: r.LeaseToken, Result: value},
	}
}

//go:embed *.schema.json
var files embed.FS

func schema(name string) *jsonschema.Schema {
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	for _, file := range []string{"envelope.schema.json", name} {
		f, err := files.Open(file)
		if err != nil {
			panic(err)
		}
		doc, err := jsonschema.UnmarshalJSON(f)
		f.Close()
		if err != nil {
			panic(err)
		}
		if err = c.AddResource(file, doc); err != nil {
			panic(err)
		}
	}
	return c.MustCompile(name)
}

var requests = schema("request.schema.json")
var results = schema("result.schema.json")

func decode(body []byte, s *jsonschema.Schema, dst any) error {
	if len(body) > 128<<10 {
		return fmt.Errorf("oversize message")
	}
	obj, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil || s.Validate(obj) != nil {
		return fmt.Errorf("invalid check message")
	}
	return json.Unmarshal(body, dst)
}

func DecodeRequest(body []byte) (Request, error) {
	var v Request
	err := decode(body, requests, &v)
	if err == nil && v.Config.TimeoutSeconds >= v.Config.IntervalSeconds {
		err = fmt.Errorf("invalid check interval")
	}
	return v, err
}

func DecodeResult(body []byte) (Result, error) {
	var v Result
	err := decode(body, results, &v)
	if err == nil && v.ID == v.RequestID {
		err = fmt.Errorf("reused event id")
	}
	if err == nil {
		err = v.Validate()
	}
	return v, err
}
