package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/job-engine/model"
)

// Queue is the persistent job queue backed by SQLite via GORM.
type Queue struct {
	db      *gorm.DB
	notify  chan struct{} // signals workers that a new job is available
	mu      sync.Mutex
}

// NewQueue initialises the queue and runs schema migrations.
func NewQueue(db *gorm.DB) (*Queue, error) {
	if err := db.AutoMigrate(&model.Job{}, &model.JobLog{}); err != nil {
		return nil, fmt.Errorf("job queue migration: %w", err)
	}
	// recover any jobs that were mid-flight when the process died
	if err := db.Model(&model.Job{}).
		Where("state = ?", model.JobRunning).
		Updates(map[string]interface{}{
			"state":       model.JobPending,
			"worker_id":   "",
			"progress":    0,
			"started_at":  nil,
		}).Error; err != nil {
		return nil, fmt.Errorf("job queue recovery: %w", err)
	}
	return &Queue{db: db, notify: make(chan struct{}, 64)}, nil
}

// Enqueue creates and persists a new job. Returns the job ID.
func (q *Queue) Enqueue(req model.CreateJobRequest) (model.Job, error) {
	payload := ""
	if req.Payload != nil {
		b, err := json.Marshal(req.Payload)
		if err != nil {
			return model.Job{}, fmt.Errorf("serialize payload: %w", err)
		}
		payload = string(b)
	}
	if req.Priority == 0 {
		req.Priority = 5
	}
	if req.MaxRetries == 0 {
		req.MaxRetries = 3
	}

	job := model.Job{
		ID:         uuid.NewString(),
		Type:       req.Type,
		State:      model.JobPending,
		Priority:   req.Priority,
		Payload:    payload,
		MaxRetries: req.MaxRetries,
		CreatedAt:  time.Now(),
	}
	if err := q.db.Create(&job).Error; err != nil {
		return model.Job{}, fmt.Errorf("persist job: %w", err)
	}
	q.signalWorkers()
	return job, nil
}

// Dequeue pops the highest-priority pending job for a worker.
// Returns (job, true) or (zero, false) if queue is empty.
func (q *Queue) Dequeue(workerID string) (model.Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	var job model.Job
	tx := q.db.Where("state = ?", model.JobPending).
		Order("priority ASC, created_at ASC").
		First(&job)
	if tx.Error != nil {
		return model.Job{}, false
	}

	now := time.Now()
	updates := map[string]interface{}{
		"state":     model.JobRunning,
		"worker_id": workerID,
		"started_at": &now,
	}
	if err := q.db.Model(&job).Updates(updates).Error; err != nil {
		return model.Job{}, false
	}
	job.State = model.JobRunning
	job.WorkerID = workerID
	job.StartedAt = &now
	return job, true
}

// Complete marks a job as complete.
func (q *Queue) Complete(jobID string) {
	now := time.Now()
	q.db.Model(&model.Job{}).Where("id = ?", jobID).Updates(map[string]interface{}{
		"state":       model.JobComplete,
		"progress":    100,
		"finished_at": &now,
	})
}

// Fail marks a job failed. If retries remain it re-queues as pending.
func (q *Queue) Fail(jobID string, errMsg string) {
	var job model.Job
	if q.db.First(&job, "id = ?", jobID).Error != nil {
		return
	}

	now := time.Now()
	if job.RetryCount < job.MaxRetries {
		q.db.Model(&job).Updates(map[string]interface{}{
			"state":       model.JobPending,
			"error":       errMsg,
			"retry_count": job.RetryCount + 1,
			"worker_id":   "",
			"started_at":  nil,
		})
		logger.Info("job re-queued for retry",
			zap.String("job_id", jobID),
			zap.Int("retry", job.RetryCount+1),
			zap.Int("max", job.MaxRetries))
		q.signalWorkers()
	} else {
		q.db.Model(&job).Updates(map[string]interface{}{
			"state":       model.JobFailed,
			"error":       errMsg,
			"finished_at": &now,
		})
	}
}

// Cancel cancels a pending or running job.
func (q *Queue) Cancel(jobID string) error {
	res := q.db.Model(&model.Job{}).
		Where("id = ? AND state IN (?, ?)", jobID, model.JobPending, model.JobRunning).
		Updates(map[string]interface{}{
			"state":     model.JobCancelled,
			"finished_at": time.Now(),
		})
	if res.RowsAffected == 0 {
		return fmt.Errorf("job %s not found or already terminal", jobID)
	}
	return nil
}

// UpdateProgress sets job.progress and progress_detail.
func (q *Queue) UpdateProgress(jobID string, pct int, detail string) {
	q.db.Model(&model.Job{}).Where("id = ?", jobID).Updates(map[string]interface{}{
		"progress":        pct,
		"progress_detail": detail,
	})
}

// AppendLog adds a log line for a job.
func (q *Queue) AppendLog(jobID, level, msg string) {
	q.db.Create(&model.JobLog{
		JobID:     jobID,
		Level:     level,
		Message:   msg,
		Timestamp: time.Now(),
	})
}

// Get returns a job by ID.
func (q *Queue) Get(jobID string) (model.Job, error) {
	var job model.Job
	if err := q.db.First(&job, "id = ?", jobID).Error; err != nil {
		return model.Job{}, err
	}
	return job, nil
}

// List returns jobs filtered by state/type with pagination.
func (q *Queue) List(state, jobType string, limit, offset int) ([]model.Job, int64, error) {
	query := q.db.Model(&model.Job{})
	if state != "" {
		query = query.Where("state = ?", state)
	}
	if jobType != "" {
		query = query.Where("type = ?", jobType)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var jobs []model.Job
	err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&jobs).Error
	return jobs, total, err
}

// Logs returns log lines for a job.
func (q *Queue) Logs(jobID string) ([]model.JobLog, error) {
	var logs []model.JobLog
	err := q.db.Where("job_id = ?", jobID).Order("timestamp ASC").Find(&logs).Error
	return logs, err
}

// IsCancelled returns true if the job was cancelled (used by workers for cooperative cancellation).
func (q *Queue) IsCancelled(ctx context.Context, jobID string) bool {
	select {
	case <-ctx.Done():
		return true
	default:
	}
	var job model.Job
	if err := q.db.Select("state").First(&job, "id = ?", jobID).Error; err != nil {
		return false
	}
	return job.State == model.JobCancelled
}

// Wait blocks until a new job signal arrives or ctx is cancelled.
func (q *Queue) Wait(ctx context.Context) {
	select {
	case <-q.notify:
	case <-ctx.Done():
	case <-time.After(5 * time.Second): // poll fallback
	}
}

func (q *Queue) signalWorkers() {
	select {
	case q.notify <- struct{}{}:
	default:
	}
}
