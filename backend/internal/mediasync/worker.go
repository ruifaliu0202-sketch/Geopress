package mediasync

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/model"
)

type WorkerStore interface {
	ClaimMediaAccountSyncJob(context.Context, string, time.Time, time.Duration) (model.MediaAccountSyncJob, bool, error)
	RenewMediaAccountSyncJobLease(context.Context, string, string, time.Time, time.Duration) error
	FinishMediaAccountSyncJob(context.Context, model.MediaAccountSyncJob, database.MediaAccountSyncOutcome, bool, time.Time) error
}

type JobExecutor interface {
	Execute(context.Context, model.MediaAccountSyncJob) error
}

type Worker struct {
	store             WorkerStore
	executor          JobExecutor
	owner             string
	pollInterval      time.Duration
	leaseDuration     time.Duration
	heartbeatInterval time.Duration
	now               func() time.Time
}

func NewWorker(store WorkerStore, executor JobExecutor, owner string) *Worker {
	return &Worker{
		store: store, executor: executor, owner: owner,
		pollInterval: 2 * time.Second, leaseDuration: 120 * time.Second, heartbeatInterval: 30 * time.Second,
		now: func() time.Time { return time.Now().UTC() },
	}
}

func (w *Worker) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			w.runOne(ctx)
			timer.Reset(w.pollInterval)
		}
	}
}

func (w *Worker) runOne(ctx context.Context) {
	job, found, err := w.store.ClaimMediaAccountSyncJob(ctx, w.owner, w.now(), w.leaseDuration)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			log.Printf("media sync claim failed: %v", err)
		}
		return
	}
	if !found {
		return
	}
	heartbeatCtx, stopHeartbeat := context.WithCancel(ctx)
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		w.heartbeat(heartbeatCtx, job)
	}()
	err = w.execute(ctx, job)
	stopHeartbeat()
	<-heartbeatDone
	if err != nil && !errors.Is(err, database.ErrMediaAccountSyncLeaseLost) && !errors.Is(err, context.Canceled) {
		log.Printf("media sync job %s failed to persist outcome: %v", job.ID, err)
	}
}

func (w *Worker) execute(ctx context.Context, job model.MediaAccountSyncJob) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			// A connector panic must not terminate the only worker. Persist a
			// fenced retry outcome before returning control to the poll loop.
			panicErr := fmt.Errorf("media sync executor panic: %v", recovered)
			persistCtx, cancel := persistenceContext(ctx)
			defer cancel()
			if finishErr := w.store.FinishMediaAccountSyncJob(persistCtx, job, database.MediaAccountSyncOutcome{
				ErrorCode: "executor_panic", ErrorMessage: panicErr.Error(),
			}, true, w.now()); finishErr != nil && !errors.Is(finishErr, database.ErrMediaAccountSyncLeaseLost) {
				log.Printf("media sync job %s panic outcome failed: %v", job.ID, finishErr)
			}
			err = panicErr
		}
	}()
	return w.executor.Execute(ctx, job)
}

func (w *Worker) heartbeat(ctx context.Context, job model.MediaAccountSyncJob) {
	ticker := time.NewTicker(w.heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.store.RenewMediaAccountSyncJobLease(ctx, job.ID, job.LeaseToken, w.now(), w.leaseDuration); err != nil {
				return
			}
		}
	}
}
