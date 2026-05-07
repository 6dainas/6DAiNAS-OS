package model

import "time"

// JobState tracks where a job is in its lifecycle.
type JobState string

const (
	JobPending   JobState = "pending"
	JobRunning   JobState = "running"
	JobComplete  JobState = "complete"
	JobFailed    JobState = "failed"
	JobCancelled JobState = "cancelled"
)

// JobType identifies what the job does.
type JobType string

const (
	JobAppInstall    JobType = "app.install"
	JobAppUpdate     JobType = "app.update"
	JobAppUninstall  JobType = "app.uninstall"
	JobDockerPull    JobType = "docker.pull"
	JobOTAUpdate     JobType = "ota.update"
	JobStorageScan   JobType = "storage.scan"
	JobBackupRestore JobType = "backup.restore"
	JobStorageMount  JobType = "storage.mount"
)

// Job is the core domain object persisted in SQLite.
type Job struct {
	ID             string     `json:"id"              gorm:"primaryKey"`
	Type           JobType    `json:"type"            gorm:"index"`
	State          JobState   `json:"state"           gorm:"index"`
	Priority       int        `json:"priority"        gorm:"default:5"`      // 1=highest, 10=lowest
	Payload        string     `json:"payload"         gorm:"type:text"`      // JSON
	Progress       int        `json:"progress"`                              // 0-100
	ProgressDetail string     `json:"progress_detail"`
	Error          string     `json:"error,omitempty"`
	RetryCount     int        `json:"retry_count"     gorm:"default:0"`
	MaxRetries     int        `json:"max_retries"     gorm:"default:3"`
	WorkerID       string     `json:"worker_id,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

// JobLog is a single log line emitted by a running job.
type JobLog struct {
	ID        uint      `json:"-"         gorm:"primaryKey;autoIncrement"`
	JobID     string    `json:"job_id"    gorm:"index"`
	Level     string    `json:"level"`    // info | warn | error
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

// CreateJobRequest is the POST /v1/jobs body.
type CreateJobRequest struct {
	Type       JobType `json:"type"        binding:"required"`
	Priority   int     `json:"priority"`
	Payload    any     `json:"payload"`
	MaxRetries int     `json:"max_retries"`
}

// JobListResponse wraps a page of jobs.
type JobListResponse struct {
	Jobs  []Job `json:"jobs"`
	Total int64 `json:"total"`
}
