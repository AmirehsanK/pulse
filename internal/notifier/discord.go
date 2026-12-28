package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/AmirehsanK/pulse/internal/notification"
)

func webhookURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"))) {
		return "", errors.New("set PULSE_DISCORD_WEBHOOK_URL to an HTTPS webhook or loopback test URL")
	}
	q := u.Query()
	q.Set("wait", "true")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func message(c notification.Claim) string {
	name := []rune(c.Monitor)
	if len(name) > 256 {
		name = append(name[:255], '…')
	}
	at := c.OccurredAt.UTC().Format(time.RFC3339)
	if c.Event == "incident.resolved" {
		duration := c.OccurredAt.Sub(c.FirstFailureAt).Round(time.Second)
		return fmt.Sprintf("Recovered · %s · %s · Outage duration %s", string(name), at, duration)
	}
	return fmt.Sprintf("Down · %s · %s · %s", string(name), at, c.Reason)
}

// Never pass webhook URLs, response bodies or HTTP errors to the logger or API.
func (n *Notifier) deliver(ctx context.Context, c notification.Claim) notification.Report {
	report := notification.Report{Token: c.Token, Outcome: "retry"}
	payload, _ := json.Marshal(map[string]any{
		"content":          message(c),
		"allowed_mentions": map[string]any{"parse": []string{}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.webhook, bytes.NewReader(payload))
	if err != nil {
		report.Outcome = "failed"
		return report
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		return report
	}
	defer resp.Body.Close()
	switch code := resp.StatusCode; {
	case code == 200 || code == 204:
		report.Outcome = "sent"
	case code == 429:
		report.RetryAfter = retryAfter(resp)
	case code == 408 || code >= 500: // Leave transient failures retryable.
	default:
		report.Outcome = "failed"
	}
	return report
}

func retryAfter(resp *http.Response) int32 {
	secs, _ := strconv.ParseFloat(resp.Header.Get("Retry-After"), 64)
	var body struct {
		Seconds float64 `json:"retry_after"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body) == nil && body.Seconds > secs {
		secs = body.Seconds
	}
	if !(secs > 0) {
		return 1
	}
	return int32(min(math.Ceil(secs), math.MaxInt32))
}
