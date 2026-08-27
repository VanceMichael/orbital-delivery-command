package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/auth"
	"github.com/VanceMichael/orbital-delivery-command/internal/config"
	"github.com/VanceMichael/orbital-delivery-command/internal/httpapi"
	"github.com/VanceMichael/orbital-delivery-command/internal/jobs"
	"github.com/VanceMichael/orbital-delivery-command/internal/service"
	"github.com/VanceMichael/orbital-delivery-command/internal/store"
	"github.com/VanceMichael/orbital-delivery-command/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	database, err := store.Open(rootCtx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := database.SeedCatalog(rootCtx, time.Now().UTC()); err != nil {
		return err
	}
	sessions := service.NewSessionService(database, cfg.SessionTTL, "orbital-delivery-command-v1")
	if err := sessions.Bootstrap(rootCtx, cfg.BootstrapUsername, cfg.BootstrapPassword); err != nil {
		return err
	}
	if err := sessions.BootstrapRole(rootCtx, "compliance-reviewer", cfg.BootstrapPassword, auth.ComplianceReviewer); err != nil {
		return err
	}
	if err := sessions.BootstrapRole(rootCtx, "mission-controller", cfg.BootstrapPassword, auth.MissionController); err != nil {
		return err
	}
	missionService := service.NewMissionService(database)
	resourceService := service.NewResourceService(database)
	deliveryService := service.NewDeliveryService(database)
	operations := service.NewOperationsService(database)
	pool := worker.New(database, logger, "orbital-worker", cfg.WorkerConcurrency, cfg.WorkerPoll, cfg.WorkerLease)
	_ = pool.Register("clearance_notification", func(ctx context.Context, job jobs.Job) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
			logger.Info("clearance notification delivered", "job_id", job.ID, "object_id", job.ObjectID)
			return nil
		}
	})
	pool.Start(rootCtx)
	api := httpapi.New(database, sessions, missionService, resourceService, deliveryService, operations, logger)
	server := &http.Server{Addr: cfg.Address, Handler: api.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	serveErrors := make(chan error, 1)
	go func() {
		logger.Info("server listening", "address", cfg.Address, "database", cfg.DatabasePath)
		serveErrors <- server.ListenAndServe()
	}()
	select {
	case <-rootCtx.Done():
	case err := <-serveErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	pool.Wait()
	return nil
}
