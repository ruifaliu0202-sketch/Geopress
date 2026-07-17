package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"geopress/backend/internal/config"
	"geopress/backend/internal/database"
	"geopress/backend/internal/http/handler"
	"geopress/backend/internal/matrixalerts"
	"geopress/backend/internal/mediasync"

	"github.com/gin-gonic/gin"
)

type Runtime struct {
	router      *gin.Engine
	db          *database.DB
	worker      *mediasync.Worker
	alertWorker *matrixalerts.Worker
	handler     *handler.WorkspaceHandler
}

func NewRuntime(cfg config.Config) (*Runtime, error) {
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("database unavailable: %w", err)
	}
	if db == nil {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	router, workspaceHandler, err := newRouter(cfg, db)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	registry := mediasync.NewDefaultRegistry()
	executor := mediasync.NewExecutor(db, registry)
	owner, _ := os.Hostname()
	owner = fmt.Sprintf("%s:%d", owner, os.Getpid())
	alertStore := matrixalerts.NewPostgresStore(db)
	return &Runtime{router: router, db: db, worker: mediasync.NewWorker(db, executor, owner), alertWorker: matrixalerts.NewWorker(alertStore), handler: workspaceHandler}, nil
}

func (r *Runtime) Router() *gin.Engine { return r.router }

func (r *Runtime) Run(ctx context.Context, addr string) error {
	workerCtx, cancelWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{}, 2)
	go func() {
		r.worker.Run(workerCtx)
		workerDone <- struct{}{}
	}()
	go func() {
		r.alertWorker.Run(workerCtx)
		workerDone <- struct{}{}
	}()

	httpServer := &http.Server{Addr: addr, Handler: r.router, ReadHeaderTimeout: 15 * time.Second}
	serverErr := make(chan error, 1)
	go func() { serverErr <- httpServer.ListenAndServe() }()

	var runErr error
	select {
	case <-ctx.Done():
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
		runErr = httpServer.Shutdown(shutdownCtx)
		cancelShutdown()
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			runErr = err
		}
	}

	// HTTP 停止接收新请求后再取消 worker，等待 Playwright 子进程随 context 退出。
	cancelWorker()
	<-workerDone
	<-workerDone
	r.handler.StopWorkers()
	if closeErr := r.db.Close(); runErr == nil {
		runErr = closeErr
	}
	return runErr
}
