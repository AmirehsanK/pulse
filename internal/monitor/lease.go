package monitor

import "time"

// Lease grants temporary ownership of one scheduled check. Only the current
// token may complete the job, even if an earlier worker is still running.
type Lease struct {
	JobID          int64     `json:"job_id"`
	MonitorID      string    `json:"monitor_id"`
	ScheduledAt    time.Time `json:"scheduled_at"`
	LeaseToken     string    `json:"lease_token"`
	LeaseExpiresAt time.Time `json:"lease_expires_at"`
	Config         Config    `json:"config"`
}
