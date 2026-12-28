// Package monitor tracks the health and incident lifecycle of a single endpoint.
package monitor

import "errors"

type Status string

const (
	Unknown  Status = "unknown"
	Up       Status = "up"
	Degraded Status = "degraded"
	Down     Status = "down"
	Paused   Status = "paused"
)

// Outcome is the worker's assessment against the monitor's expected response.
type Outcome uint8

const (
	Missing Outcome = iota // No observation was received.
	Success
	Failure
	Timeout
)

// Event represents a change in the incident lifecycle, not every status change.
type Event string

const (
	NoEvent          Event = ""
	IncidentOpened   Event = "incident.opened"
	IncidentResolved Event = "incident.resolved"
)

// Monitor processes observations in order. Use New to set the threshold.
type Monitor struct {
	threshold int
	status    Status
	failures  int
	open      bool
	lastJob   uint64
}

func New(threshold int) (*Monitor, error) {
	if threshold < 1 {
		return nil, errors.New("failure threshold must be positive")
	}
	return &Monitor{threshold: threshold, status: Unknown}, nil
}

// Restore rehydrates the state locked by a result transaction.
func Restore(threshold int, status Status, failures int, open bool, lastJob uint64) (*Monitor, error) {
	m, err := New(threshold)
	if err != nil {
		return nil, err
	}
	m.status, m.failures, m.open, m.lastJob = status, failures, open, lastJob
	return m, nil
}

func (m *Monitor) Status() Status           { return m.status }
func (m *Monitor) ConsecutiveFailures() int { return m.failures }
func (m *Monitor) IncidentOpen() bool       { return m.open }

// Observe accepts a positive, increasing job sequence per monitor. Retries reuse
// their original sequence. Missing observations do not consume a sequence.
func (m *Monitor) Observe(job uint64, outcome Outcome) Event {
	if job <= m.lastJob || outcome == Missing || outcome > Timeout {
		return NoEvent
	}
	m.lastJob = job
	if m.status == Paused {
		return NoEvent
	}

	switch outcome {
	case Success:
		m.status = Up
		m.failures = 0
		if m.open {
			m.open = false
			return IncidentResolved
		}
	case Failure, Timeout:
		m.failures++
		if !m.open && m.failures < m.threshold {
			m.status = Degraded
			return NoEvent
		}
		m.status = Down
		if !m.open {
			m.open = true
			return IncidentOpened
		}
	}
	return NoEvent
}

func (m *Monitor) Pause() { m.status = Paused }

// Resume starts a fresh observation window. Only a successful probe can
// resolve an incident that was already open when checks were paused.
func (m *Monitor) Resume() {
	if m.status != Paused {
		return
	}
	m.status = Unknown
	if !m.open {
		m.failures = 0
	}
}
