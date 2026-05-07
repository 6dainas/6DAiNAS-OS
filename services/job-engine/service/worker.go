package service

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"github.com/iampmpksamy/6dainas-os/services/job-engine/model"
)

// WorkerPool manages N concurrent job workers.
type WorkerPool struct {
	queue       *Queue
	concurrency int
	handlers    map[model.JobType]JobHandler
}

// JobHandler is a function that executes one job.
// It must:
//   - periodically call q.UpdateProgress(jobID, pct, detail)
//   - call q.IsCancelled(ctx, jobID) and return if true
//   - return nil on success, error on failure
type JobHandler func(ctx context.Context, job model.Job, q *Queue) error

// NewWorkerPool creates a pool. Call RegisterHandler then Start.
func NewWorkerPool(queue *Queue, concurrency int) *WorkerPool {
	if concurrency < 1 {
		concurrency = 4
	}
	return &WorkerPool{
		queue:       queue,
		concurrency: concurrency,
		handlers:    make(map[model.JobType]JobHandler),
	}
}

// RegisterHandler wires a JobHandler for a given job type.
func (p *WorkerPool) RegisterHandler(jt model.JobType, h JobHandler) {
	p.handlers[jt] = h
}

// Start launches concurrency goroutines. It blocks until ctx is cancelled.
func (p *WorkerPool) Start(ctx context.Context) {
	logger.Info("job worker pool starting", zap.Int("workers", p.concurrency))
	for i := 0; i < p.concurrency; i++ {
		workerID := fmt.Sprintf("worker-%d", i+1)
		go p.runWorker(ctx, workerID)
	}
	<-ctx.Done()
	logger.Info("job worker pool stopped")
}

func (p *WorkerPool) runWorker(ctx context.Context, workerID string) {
	for {
		if ctx.Err() != nil {
			return
		}
		job, ok := p.queue.Dequeue(workerID)
		if !ok {
			p.queue.Wait(ctx)
			continue
		}
		p.execute(ctx, workerID, job)
	}
}

func (p *WorkerPool) execute(ctx context.Context, workerID string, job model.Job) {
	logger.Info("job started",
		zap.String("worker", workerID),
		zap.String("job_id", job.ID),
		zap.String("type", string(job.Type)))

	p.queue.AppendLog(job.ID, "info", fmt.Sprintf("picked up by %s", workerID))

	handler, ok := p.handlers[job.Type]
	if !ok {
		msg := fmt.Sprintf("no handler registered for job type %q", job.Type)
		p.queue.AppendLog(job.ID, "error", msg)
		p.queue.Fail(job.ID, msg)
		return
	}

	// job-scoped context — cancelled when the pool stops
	if err := handler(ctx, job, p.queue); err != nil {
		logger.Error("job failed",
			zap.String("job_id", job.ID),
			zap.Error(err))
		p.queue.AppendLog(job.ID, "error", err.Error())
		p.queue.Fail(job.ID, err.Error())
		return
	}

	p.queue.Complete(job.ID)
	p.queue.AppendLog(job.ID, "info", "job completed successfully")
	logger.Info("job complete",
		zap.String("worker", workerID),
		zap.String("job_id", job.ID))
}
