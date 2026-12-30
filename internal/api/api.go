// Package api holds the JSON messages exchanged between vigil-probe and
// vigil-server. Both programs import it, so they always agree on the format.
//
// Every request except Enroll carries the region's key in an
// "Authorization: Bearer <key>" header.
package api

import "time"

// Paths of the probe API on vigil-server.
const (
	PathEnroll      = "/api/v1/enroll"
	PathHeartbeat   = "/api/v1/heartbeat"
	PathMonitors    = "/api/v1/monitors"
	PathResults     = "/api/v1/results"
	PathLocalResult = "/api/v1/local-result"
)

// EnrollRequest is sent once by a new probe. JoinCode is shown in the portal
// when the region is added.
type EnrollRequest struct {
	JoinCode string `json:"join_code"`
}

// EnrollResponse gives the probe its permanent key. The region still has to
// be approved in the portal before its results count.
type EnrollResponse struct {
	RegionID int64  `json:"region_id"`
	Name     string `json:"name"`
	Key      string `json:"key"`
}

// HeartbeatRequest tells the server the probe is alive.
type HeartbeatRequest struct {
	// SelfHealthy is false when the probe cannot reach the internet itself.
	SelfHealthy bool `json:"self_healthy"`
}

// Region statuses a probe can see in a HeartbeatResponse.
const (
	RegionPending = "pending" // enrolled, waiting for approval in the portal
	RegionActive  = "active"  // approved; results count
	RegionRetired = "retired" // no longer used
)

// HeartbeatResponse tells the probe its region's status.
type HeartbeatResponse struct {
	Name   string `json:"name"`   // the region's name, for the probe's log
	Status string `json:"status"` // one of the Region* constants
}

// Monitor is one thing the probe must check.
type Monitor struct {
	ID               int64  `json:"id"`
	Kind             string `json:"kind"`
	Target           string `json:"target"`
	IntervalSeconds  int    `json:"interval_seconds"`
	TimeoutMillis    int    `json:"timeout_millis"`
	ExpectedStatus   int    `json:"expected_status"`
	Keyword          string `json:"keyword"`
	MaxLatencyMillis int    `json:"max_latency_millis"`
}

// MonitorsResponse lists the monitors assigned to the region.
type MonitorsResponse struct {
	Monitors   []Monitor   `json:"monitors"`
	LocalCheck *LocalCheck `json:"local_check,omitempty"`
}

// LocalCheck is a one-off check for this probe using the alternate target.
type LocalCheck struct {
	ID      int64   `json:"id"`
	Monitor Monitor `json:"monitor"`
}

// LocalResult is the outcome of a LocalCheck. It never counts in a vote.
type LocalResult struct {
	ID            int64  `json:"id"`
	Healthy       bool   `json:"healthy"`
	Unsupported   bool   `json:"unsupported,omitempty"`
	LatencyMicros int64  `json:"latency_micros"`
	StatusCode    int    `json:"status_code"`
	Reason        string `json:"reason"`
}

// Result is the outcome of one scheduled check.
type Result struct {
	MonitorID int64 `json:"monitor_id"`
	// CheckedAt is the planned start of the check. All regions share it,
	// which lets the server group their results into one round.
	CheckedAt     time.Time `json:"checked_at"`
	Healthy       bool      `json:"healthy"`
	LatencyMicros int64     `json:"latency_micros"` // response time in microseconds
	StatusCode    int       `json:"status_code"`
	Reason        string    `json:"reason"` // why it failed; empty when healthy
	Attempts      int       `json:"attempts"`
	CertExpires   time.Time `json:"cert_expires,omitzero"`
	// Unsupported is true when the probe cannot run this kind of check at
	// all (e.g. it may not send pings). The server leaves such a result out
	// of the vote. Older probes never send it, and older servers ignore it
	// and see a failure, as before.
	Unsupported bool `json:"unsupported,omitempty"`
}

// ResultsRequest sends a batch of results.
type ResultsRequest struct {
	// SelfHealthy is false when the probe could not reach the internet
	// itself; the server then ignores these results.
	SelfHealthy bool     `json:"self_healthy"`
	Results     []Result `json:"results"`
}

// Error is the body of every error response.
type Error struct {
	Error string `json:"error"`
}
