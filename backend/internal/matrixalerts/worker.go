package matrixalerts

import (
	"context"
	"errors"
	"log"
	"time"
)

type Worker struct {
	store        EvaluationStore
	pollInterval time.Duration
	now          func() time.Time
}

func NewWorker(store EvaluationStore) *Worker {
	return &Worker{store: store, pollInterval: time.Minute, now: func() time.Time { return time.Now().UTC() }}
}

func (w *Worker) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := w.EvaluateOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("matrix alert evaluation failed: %v", err)
			}
			timer.Reset(w.pollInterval)
		}
	}
}

func (w *Worker) EvaluateOnce(ctx context.Context) error {
	input, err := w.store.LoadEvaluationInput(ctx)
	if err != nil {
		return err
	}
	now := w.now()
	return w.store.ApplyDecisions(ctx, Evaluate(input, now), now)
}
