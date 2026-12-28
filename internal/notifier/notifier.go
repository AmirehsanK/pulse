// Package notifier delivers leased Discord alerts independently of check execution.
package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/AmirehsanK/pulse/internal/notification"
)

type Notifier struct {
	endpoint, webhook string
	client            *http.Client
}

func New(apiURL, raw string) (*Notifier, error) {
	webhook, err := webhookURL(raw)
	if err != nil {
		return nil, err
	}
	return &Notifier{
		endpoint: apiURL + "/internal/v1/notifications", webhook: webhook,
		client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (n *Notifier) Run(ctx context.Context) {
	for ctx.Err() == nil {
		delay, err := n.process(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("notifier: %v", err)
			delay = max(delay, time.Second)
		}
		if delay > 0 && !wait(ctx, delay) {
			return
		}
	}
}

func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func (n *Notifier) process(ctx context.Context) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.endpoint+"/claim", nil)
	if err != nil {
		return 0, errors.New("invalid notification API URL")
	}
	resp, err := n.client.Do(req)
	if err != nil {
		return 0, errors.New("cannot reach notification API")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 204 {
		return time.Second, nil
	}
	if resp.StatusCode != 200 {
		return 0, fmt.Errorf("claim returned HTTP %d", resp.StatusCode)
	}
	var c notification.Claim
	if json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&c) != nil ||
		c.ID == "" || c.Token == "" || time.Until(c.ExpiresAt) < 10*time.Second ||
		(c.Event != "incident.opened" && c.Event != "incident.resolved") {
		return 0, errors.New("invalid or expiring notification lease")
	}
	ctx, cancel := context.WithDeadline(ctx, c.ExpiresAt)
	defer cancel()
	r := n.deliver(ctx, c)
	if r.Outcome != "sent" {
		log.Printf("notification %s: %s", c.ID, r.Outcome)
	}
	// A rate limit applies to this webhook, including other queued alerts.
	return time.Duration(r.RetryAfter) * time.Second, n.report(ctx, c.ID, r)
}

// Retry the acknowledgment separately so a lost API response never triggers
// another webhook call within this lease.
func (n *Notifier) report(ctx context.Context, id string, r notification.Report) error {
	payload, _ := json.Marshal(r)
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 && !wait(ctx, time.Duration(attempt)*200*time.Millisecond) {
			return ctx.Err()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.endpoint+"/"+id+"/result", bytes.NewReader(payload))
		if err != nil {
			return errors.New("invalid notification API URL")
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := n.client.Do(req)
		if err != nil {
			continue
		}
		resp.Body.Close()
		if resp.StatusCode == 204 {
			return nil
		}
		if resp.StatusCode < 500 && resp.StatusCode != 429 && resp.StatusCode != 408 {
			return fmt.Errorf("report returned HTTP %d", resp.StatusCode)
		}
	}
	return errors.New("notification report unconfirmed")
}
