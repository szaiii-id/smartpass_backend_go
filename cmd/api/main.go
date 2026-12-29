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

	"smartpass_api/internal/config"
	"smartpass_api/internal/database"
	"smartpass_api/internal/handler"
	"smartpass_api/internal/repository"
	"smartpass_api/internal/routes"
	"smartpass_api/internal/seeder"
	"smartpass_api/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("konfigurasi tidak valid", "error", err)
		os.Exit(1)
	}
	setupLogger(cfg)

	db, err := database.Open(cfg)
	if err != nil {
		slog.Error("gagal terhubung ke database", "error", err)
		os.Exit(1)
	}
	if cfg.RunMigrations {
		if err := database.Migrate(cfg); err != nil {
			slog.Error("gagal menjalankan migrasi", "error", err)
			os.Exit(1)
		}
	}
	if cfg.SeedDemo {
		if err := seeder.Seed(db, cfg); err != nil {
			slog.Error("gagal menjalankan seeder", "error", err)
			os.Exit(1)
		}
	}

	authRepo := repository.NewAuthRepository(db)
	eventRepo := repository.NewEventRepository(db)
	orderRepo := repository.NewOrderRepository(db, cfg.Location)
	ticketRepo := repository.NewTicketRepository(db, cfg.Location)
	adminRepo := repository.NewAdminRepository(db)

	authService := service.NewAuthService(authRepo, cfg.Location, cfg.TokenTTL)
	eventService := service.NewEventService(eventRepo)
	orderService := service.NewOrderService(orderRepo, eventRepo, cfg, cfg.Location)
	ticketService := service.NewTicketService(ticketRepo)
	adminService := service.NewAdminService(adminRepo, cfg.Location)

	deps := routes.Dependencies{
		Auth:        handler.NewAuthHandler(authService),
		Event:       handler.NewEventHandler(eventService, cfg.Location),
		Order:       handler.NewOrderHandler(orderService, cfg),
		Ticket:      handler.NewTicketHandler(ticketService, cfg.Location),
		Admin:       handler.NewAdminEventHandler(adminService, cfg.Location),
		AdminOrder:  handler.NewAdminOrderHandler(adminService, cfg.Location),
		AdminUser:   handler.NewAdminUserHandler(adminService, cfg.Location),
		AdminReport: handler.NewAdminReportHandler(adminService, cfg.Location),
	}
	router := routes.New(cfg, db, deps, authRepo)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	workerCtx, stopWorkers := context.WithCancel(context.Background())
	defer stopWorkers()
	go runOrderExpirySweeper(workerCtx, orderRepo, cfg.Location, orderExpirySweepInterval)

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("SmartPass API berjalan", "addr", server.Addr, "env", cfg.AppEnv)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		slog.Error("server berhenti tidak normal", "error", err)
		os.Exit(1)
	case sig := <-stop:
		slog.Info("menerima sinyal, mematikan server", "signal", sig.String())
	}

	stopWorkers()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		slog.Error("gagal mematikan server dengan rapi", "error", err)
		os.Exit(1)
	}
	slog.Info("server berhenti")
}

const orderExpirySweepInterval = 30 * time.Second

// runOrderExpirySweeper periodically releases quota held by unpaid orders
// whose hold has lapsed. It runs once immediately so quota from a previous
// process is reclaimed right after startup.
func runOrderExpirySweeper(
	ctx context.Context,
	repo repository.OrderRepository,
	loc *time.Location,
	interval time.Duration,
) {
	sweep := func() {
		released, err := repo.ReleaseExpired(ctx, time.Now().In(loc))
		if err != nil {
			if ctx.Err() == nil {
				slog.Error("gagal melepas order kedaluwarsa", "error", err)
			}
			return
		}
		if released > 0 {
			slog.Info("order kedaluwarsa dilepas", "count", released)
		}
	}

	sweep()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweep()
		}
	}
}

func setupLogger(cfg *config.Config) {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var handler slog.Handler
	if cfg.IsProduction() {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(handler))
}
