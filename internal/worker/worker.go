// Package worker claims scheduled checks and returns observations to the Pulse API.
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/AmirehsanK/pulse/internal/monitor"
	"github.com/AmirehsanK/pulse/internal/target"
)

type Worker struct {
	checks    string
	allowed   target.Origins
	api       *http.Client
	transport *http.Transport
}

func New(apiURL string, allowed target.Origins) *Worker {
	return &Worker{
		checks:  apiURL + "/internal/v1/checks",
		allowed: allowed,
		api: &http.Client{
			Timeout:       2 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		// Direct connections only. Each probe uses a fresh connection.
		transport: &http.Transport{DisableKeepAlives: true},
	}
}

// Run reserves a slot before claiming a job and holds it through submission.
func (w *Worker) Run(ctx context.Context, concurrency int) {
	var slots sync.WaitGroup
	for range concurrency {
		slots.Go(func() {
			for ctx.Err() == nil {
				job, err := w.claim(ctx)
				if job != nil {
					if err = w.check(ctx, *job); err == nil {
						continue
					}
				}
				if err != nil && ctx.Err() == nil {
					log.Printf("worker: %v", err)
				}
				if !wait(ctx, time.Second) {
					return
				}
			}
		})
	}
	slots.Wait()
}

func wait(ctx context.Context, delay time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(delay):
		return true
	}
}

func (w *Worker) claim(ctx context.Context) (*monitor.Lease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.checks+"/claim", nil)
	if err != nil {
		return nil, err
	}
	resp, err := w.api.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
		var job monitor.Lease
		if err := json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&job); err != nil {
			return nil, errors.New("invalid claim response")
		}
		return &job, nil
	default:
		return nil, fmt.Errorf("claim returned HTTP %d", resp.StatusCode)
	}
}

func (w *Worker) check(ctx context.Context, job monitor.Lease) error {
	if job.JobID <= 0 || job.LeaseToken == "" || job.Config.TimeoutSeconds <= 0 ||
		job.Config.ExpectedStatus < 100 || job.Config.ExpectedStatus > 599 {
		return errors.New("invalid lease")
	}
	ctx, cancel := context.WithDeadline(ctx, job.LeaseExpiresAt)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	result, err := w.probe(ctx, job.Config)
	if err != nil {
		return fmt.Errorf("job %d: %w", job.JobID, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return w.submit(ctx, job.JobID, monitor.Submission{LeaseToken: job.LeaseToken, Result: result})
}

func (w *Worker) probe(ctx context.Context, c monitor.Config) (monitor.Result, error) {
	if err := w.allowed.Validate(c.URL); err != nil {
		return monitor.Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.TimeoutSeconds)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return monitor.Result{}, errors.New("invalid probe request")
	}

	// RoundTrip returns the first response headers without following redirects.
	start := time.Now()
	resp, err := w.transport.RoundTrip(req)
	ms := int32(min(time.Since(start).Milliseconds(), math.MaxInt32))
	result := monitor.Result{Outcome: "failure", LatencyMS: &ms}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			result.Outcome = "timeout"
		} else {
			// Transport errors can include the target URL and query parameters.
			result.ErrorMessage = new("HTTP request failed")
		}
		return result, nil
	}
	resp.Body.Close()
	result.HTTPStatus = &resp.StatusCode
	if resp.StatusCode == int(c.ExpectedStatus) {
		result.Outcome = "success"
	}
	return result, nil
}

func (w *Worker) submit(ctx context.Context, id int64, observation monitor.Submission) error {
	payload, err := json.Marshal(observation)
	if err != nil {
		return err
	}
	url := fmt.Sprintf("%s/%d/result", w.checks, id)
	// Reuse the exact observation even if the previous acknowledgment was lost.
	const maxAttempts = 3
	for attempt := 1; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := w.api.Do(req)
		if err == nil {
			resp.Body.Close()
			code := resp.StatusCode
			if code == http.StatusNoContent {
				return nil
			}
			err = fmt.Errorf("result returned HTTP %d", code)
			if code < 500 && code != http.StatusRequestTimeout && code != http.StatusTooManyRequests {
				return fmt.Errorf("job %d: %w", id, err)
			}
		}
		if attempt == maxAttempts {
			return fmt.Errorf("job %d submission failed: %w", id, err)
		}
		if !wait(ctx, (100*time.Millisecond)<<(attempt-1)) {
			return ctx.Err()
		}
	}
}
