// Command api runs the hospital middleware HTTP service.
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

	"github.com/agnos-assignment/hospital-middleware/internal/config"
	"github.com/agnos-assignment/hospital-middleware/internal/db"
	"github.com/agnos-assignment/hospital-middleware/internal/handler"
	"github.com/agnos-assignment/hospital-middleware/internal/hisclient"
	"github.com/agnos-assignment/hospital-middleware/internal/repository"
	"github.com/agnos-assignment/hospital-middleware/internal/service"
	"github.com/agnos-assignment/hospital-middleware/internal/token"
	"github.com/gin-gonic/gin"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("service stopped with error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		return err
	}
	defer func() { _ = pool.Close() }()

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	logger.Info("database ready, migrations applied")

	tokenManager := token.NewManager(cfg.JWTSecret, cfg.JWTTTL)
	hisClient := hisclient.NewHospitalAClient(cfg.HISHospitalABase, cfg.HISTimeout)

	staffService := service.NewStaffService(
		repository.NewHospitalRepository(pool),
		repository.NewStaffRepository(pool),
		tokenManager,
		0,
	)
	patientService := service.NewPatientService(repository.NewPatientRepository(pool), hisClient)

	router := handler.NewRouter(handler.RouterDeps{
		Logger:      logger,
		TokenParser: tokenManager,
		Staff:       handler.NewStaffHandler(staffService),
		Patient:     handler.NewPatientHandler(patientService),
		Health:      handler.NewHealthHandler(pool),
	})

	server := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("http server listening", slog.String("addr", server.Addr))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("server stopped cleanly")
	return nil
}
