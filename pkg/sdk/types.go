package sdk

import "time"

// JobStatus represents the current state of a job.
type JobStatus string

const (
	StatusPending    JobStatus = "pending"
	StatusProcessing JobStatus = "processing"
	StatusCompleted  JobStatus = "completed"
	StatusFailed     JobStatus = "failed"
)

// JobOptions configures what audio to generate.
type JobOptions struct {
	GenerateSFX    bool    `json:"generate_sfx"`
	GenerateSpeech bool    `json:"generate_speech"`
	Language       string  `json:"language,omitempty"`
	Voice          string  `json:"voice,omitempty"`
	SFXVolume      float64 `json:"sfx_volume,omitempty"`
	SpeechVolume   float64 `json:"speech_volume,omitempty"`
}

// Job represents an audio generation job.
type Job struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"project_id"`
	VideoURL    string     `json:"video_url"`
	Status      JobStatus  `json:"status"`
	Priority    int        `json:"priority"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	AudioURL    string     `json:"audio_url,omitempty"`
	Error       string     `json:"error,omitempty"`
	WebhookURL  string     `json:"webhook_url,omitempty"`
	Options     JobOptions `json:"options"`
	DurationSec float64    `json:"duration_sec,omitempty"`
}

// SubmitRequest is the payload for creating a new job.
type SubmitRequest struct {
	VideoURL   string     `json:"video_url"`
	ProjectID  string     `json:"project_id"`
	Priority   int        `json:"priority,omitempty"`
	WebhookURL string     `json:"webhook_url,omitempty"`
	Options    JobOptions `json:"options"`
}

// JobListResponse is the response for listing jobs.
type JobListResponse struct {
	Jobs   []*Job `json:"jobs"`
	Total  int    `json:"total"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

// ErrorResponse is returned on API errors.
type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Details string `json:"details,omitempty"`
}

// UsageRecord tracks resource usage for billing.
type UsageRecord struct {
	ProjectID   string    `json:"project_id"`
	JobID       string    `json:"job_id"`
	DurationSec float64   `json:"duration_sec"`
	ComputeMs   int64     `json:"compute_ms"`
	Timestamp   time.Time `json:"timestamp"`
	Units       float64   `json:"units"` // billable units
}

// ProjectUsage aggregates usage for a project.
type ProjectUsage struct {
	ProjectID     string    `json:"project_id"`
	TotalJobs     int       `json:"total_jobs"`
	TotalUnits    float64   `json:"total_units"`
	TotalDuration float64   `json:"total_duration_sec"`
	PeriodStart   time.Time `json:"period_start"`
	PeriodEnd     time.Time `json:"period_end"`
}

// APIKey represents a project's API key.
type APIKey struct {
	Key       string    `json:"key"`
	ProjectID string    `json:"project_id"`
	CreatedAt time.Time `json:"created_at"`
	Active    bool      `json:"active"`
	Label     string    `json:"label,omitempty"`
}

// WebSocketEvent is sent to clients over WebSocket connections.
type WebSocketEvent struct {
	Type    string    `json:"type"`
	JobID   string    `json:"job_id"`
	Status  JobStatus `json:"status"`
	Payload any       `json:"payload,omitempty"`
	At      time.Time `json:"at"`
}
