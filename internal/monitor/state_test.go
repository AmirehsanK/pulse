package monitor

import "testing"

func TestObservations(t *testing.T) {
	type step struct {
		job      uint64
		outcome  Outcome
		status   Status
		failures int
		event    Event
	}
	tests := []struct {
		name      string
		threshold int
		steps     []step
	}{
		{
			name:      "README checkout API: 200 503 503 503 503 200",
			threshold: 3,
			steps: []step{
				{1, Success, Up, 0, NoEvent},
				{2, Failure, Degraded, 1, NoEvent},
				{3, Failure, Degraded, 2, NoEvent},
				{4, Failure, Down, 3, IncidentOpened},
				{5, Failure, Down, 4, NoEvent},
				{6, Success, Up, 0, IncidentResolved},
			},
		},
		{
			name:      "threshold one and separate outages",
			threshold: 1,
			steps: []step{
				{1, Timeout, Down, 1, IncidentOpened},
				{2, Missing, Down, 1, NoEvent},
				{3, Failure, Down, 2, NoEvent},
				{4, Success, Up, 0, IncidentResolved},
				{5, Success, Up, 0, NoEvent},
				{6, Failure, Down, 1, IncidentOpened},
			},
		},
		{
			name:      "missing data preserves state and success clears a partial streak",
			threshold: 3,
			steps: []step{
				{1, Missing, Unknown, 0, NoEvent},
				{2, Timeout, Degraded, 1, NoEvent},
				{3, Missing, Degraded, 1, NoEvent},
				{4, Failure, Degraded, 2, NoEvent},
				{5, Success, Up, 0, NoEvent},
				{6, Missing, Up, 0, NoEvent},
				{7, Timeout, Degraded, 1, NoEvent},
			},
		},
		{
			name:      "replayed and older jobs cannot advance or reopen an incident",
			threshold: 3,
			steps: []step{
				{1, Failure, Degraded, 1, NoEvent},
				{1, Failure, Degraded, 1, NoEvent},
				{2, Failure, Degraded, 2, NoEvent},
				{3, Timeout, Down, 3, IncidentOpened},
				{3, Timeout, Down, 3, NoEvent},
				{4, Success, Up, 0, IncidentResolved},
				{1, Failure, Up, 0, NoEvent},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := New(tt.threshold)
			if err != nil {
				t.Fatal(err)
			}
			checkState(t, m, Unknown, 0, false)
			for i, s := range tt.steps {
				if got := m.Observe(s.job, s.outcome); got != s.event {
					t.Fatalf("step %d: event = %q, want %q", i+1, got, s.event)
				}
				checkState(t, m, s.status, s.failures, s.status == Down)
			}
		})
	}
}

func TestPauseResume(t *testing.T) {
	for _, tt := range []struct {
		name            string
		threshold       int
		open            bool
		resumedFailures int
		nextStatus      Status
		recovery        Event
	}{
		{"open incident survives pause", 1, true, 1, Down, IncidentResolved},
		{"partial streak resets on resume", 3, false, 0, Degraded, NoEvent},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := New(tt.threshold)
			if err != nil {
				t.Fatal(err)
			}
			m.Observe(1, Failure)
			m.Pause()
			m.Pause()
			if got := m.Observe(2, Success); got != NoEvent {
				t.Fatalf("paused check emitted %q", got)
			}
			checkState(t, m, Paused, 1, tt.open)
			m.Resume()
			checkState(t, m, Unknown, tt.resumedFailures, tt.open)
			if got := m.Observe(2, Success); got != NoEvent {
				t.Fatalf("replayed paused check emitted %q", got)
			}
			checkState(t, m, Unknown, tt.resumedFailures, tt.open)
			if got := m.Observe(3, Timeout); got != NoEvent {
				t.Fatalf("first failure after resume emitted %q", got)
			}
			m.Resume()
			checkState(t, m, tt.nextStatus, tt.resumedFailures+1, tt.open)
			if got := m.Observe(4, Success); got != tt.recovery {
				t.Fatalf("recovery = %q, want %q", got, tt.recovery)
			}
			checkState(t, m, Up, 0, false)
		})
	}
}

func TestFirstSuccessAfterResumeResolvesIncident(t *testing.T) {
	m, err := New(1)
	if err != nil {
		t.Fatal(err)
	}
	m.Observe(1, Failure)
	m.Pause()
	m.Resume()
	if got := m.Observe(2, Success); got != IncidentResolved {
		t.Fatalf("first success after resume emitted %q, want %q", got, IncidentResolved)
	}
	checkState(t, m, Up, 0, false)
}

func TestIgnoredObservationsDoNotConsumeJob(t *testing.T) {
	m, err := New(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range []Outcome{Missing, Outcome(255)} {
		if got := m.Observe(1, outcome); got != NoEvent {
			t.Fatalf("ignored outcome %d emitted %q", outcome, got)
		}
		checkState(t, m, Unknown, 0, false)
	}
	m.Observe(1, Success)
	checkState(t, m, Up, 0, false)
}

func TestInvalidThreshold(t *testing.T) {
	for _, threshold := range []int{0, -1} {
		if _, err := New(threshold); err == nil {
			t.Errorf("accepted threshold %d", threshold)
		}
	}
}

func checkState(t *testing.T, m *Monitor, status Status, failures int, open bool) {
	t.Helper()
	if m.Status() != status || m.ConsecutiveFailures() != failures || m.IncidentOpen() != open {
		t.Fatalf("got (%s, %d, open=%t), want (%s, %d, open=%t)",
			m.Status(), m.ConsecutiveFailures(), m.IncidentOpen(), status, failures, open)
	}
}
