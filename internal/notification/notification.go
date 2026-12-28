// Package notification defines the internal Discord delivery contract.
package notification

import "time"

type Claim struct {
	ID             string    `json:"id"`
	Token          string    `json:"lease_token"`
	ExpiresAt      time.Time `json:"lease_expires_at"`
	Monitor        string    `json:"monitor"`
	Event          string    `json:"event_type"`
	OccurredAt     time.Time `json:"occurred_at"`
	FirstFailureAt time.Time `json:"first_failure_at"`
	Reason         string    `json:"reason"`
}

type Report struct {
	Token      string `json:"lease_token"`
	Outcome    string `json:"outcome"`
	RetryAfter int32  `json:"retry_after_seconds,omitempty"`
}
