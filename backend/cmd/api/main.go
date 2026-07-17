package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"geopress/backend/internal/app"
	"geopress/backend/internal/config"
)

func main() {
	cfg := config.Load()

	runtime, err := app.NewRuntime(cfg)
	if err != nil {
		log.Fatalf("create api runtime: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := runtime.Run(ctx, cfg.HTTPAddr); err != nil {
		log.Fatalf("api server stopped: %v", err)
	}
}
