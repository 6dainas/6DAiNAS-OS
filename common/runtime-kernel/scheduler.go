// Package runtimekernel — Runtime Scheduler: deterministic service startup ordering (v2.0.0)
//
// The scheduler uses the kernel dependency graph to emit services in
// topological order, waiting for each service's deps to become ready
// before signalling the next tier.
package runtimekernel

import (
	"context"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

const (
	schedulerPollInterval = 2 * time.Second
	schedulerTimeout      = 5 * time.Minute
)

// StartSignal is sent by the scheduler to tell a service it may boot.
type StartSignal struct {
	Service string
}

// Scheduler orchestrates deterministic service startup using the kernel graph.
type Scheduler struct {
	kernel *RuntimeKernel
}

// NewScheduler creates a Scheduler backed by the given kernel.
func NewScheduler(k *RuntimeKernel) *Scheduler {
	return &Scheduler{kernel: k}
}

// RunStartup emits start signals in dependency-resolved order on the returned channel.
// It waits for each tier to reach StateReady before advancing to the next tier.
// The channel is closed when all services have been signalled or ctx is cancelled.
func (s *Scheduler) RunStartup(ctx context.Context) (<-chan StartSignal, error) {
	order, err := s.kernel.StartupOrder()
	if err != nil {
		return nil, err
	}

	signals := make(chan StartSignal, len(order))

	go func() {
		defer close(signals)

		for _, svc := range order {
			if !s.waitDepsReady(ctx, svc) {
				return
			}
			select {
			case signals <- StartSignal{Service: svc}:
				logger.Info("scheduler: start signal emitted", zap.String("service", svc))
			case <-ctx.Done():
				return
			}
		}
	}()

	return signals, nil
}

// waitDepsReady blocks until all deps for svc are StateReady, or ctx is cancelled/timeout.
func (s *Scheduler) waitDepsReady(ctx context.Context, svc string) bool {
	deadline := time.Now().Add(schedulerTimeout)
	ticker := time.NewTicker(schedulerPollInterval)
	defer ticker.Stop()

	for {
		if s.kernel.IsDependencyReady(svc) {
			return true
		}
		if time.Now().After(deadline) {
			logger.Error("scheduler: timeout waiting for deps",
				zap.String("service", svc),
				zap.Duration("timeout", schedulerTimeout),
			)
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}
