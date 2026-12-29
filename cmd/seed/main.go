package main

import (
	"log/slog"
	"os"

	"smartpass_api/internal/config"
	"smartpass_api/internal/database"
	"smartpass_api/internal/seeder"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("konfigurasi tidak valid", "error", err)
		os.Exit(1)
	}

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
	if err := seeder.Seed(db, cfg); err != nil {
		slog.Error("gagal menjalankan seeder", "error", err)
		os.Exit(1)
	}
	slog.Info("seeder selesai")
}
