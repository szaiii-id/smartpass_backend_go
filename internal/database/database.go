package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	mysqlmigrate "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"smartpass_api/internal/config"
	"smartpass_api/migrations"
)

// Open connects to MySQL, configures the pool and waits for the database to
// become reachable. The retry loop makes `docker compose up -d` followed by
// `go run ./cmd/api` reliable even while MySQL is still booting.
func Open(cfg *config.Config) (*gorm.DB, error) {
	logMode := logger.Warn
	if cfg.IsProduction() {
		logMode = logger.Error
	}
	gormLogger := logger.New(
		log.New(os.Stdout, "", log.LstdFlags),
		logger.Config{
			SlowThreshold:             time.Second,
			LogLevel:                  logMode,
			IgnoreRecordNotFoundError: true,
			ParameterizedQueries:      true,
			Colorful:                  !cfg.IsProduction(),
		},
	)

	db, err := gorm.Open(mysql.Open(cfg.DSN()), &gorm.Config{
		Logger:                 gormLogger,
		NowFunc:                func() time.Time { return time.Now().In(cfg.Location) },
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
	})
	if err != nil {
		return nil, fmt.Errorf("membuka koneksi MySQL: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("mengambil sql.DB: %w", err)
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	var lastErr error
	for attempt := 1; attempt <= 15; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		lastErr = sqlDB.PingContext(ctx)
		cancel()
		if lastErr == nil {
			return db, nil
		}
		slog.Warn("menunggu MySQL siap", "attempt", attempt, "error", lastErr)
		time.Sleep(2 * time.Second)
	}
	return nil, fmt.Errorf("MySQL tidak dapat dihubungi: %w", lastErr)
}

// Migrate applies all embedded, versioned SQL migrations. It opens its own
// connection because migration files contain multiple statements, which
// requires multiStatements=true; the application connection does not need it.
func Migrate(cfg *config.Config) error {
	sqlDB, err := sql.Open("mysql", cfg.MigrationDSN())
	if err != nil {
		return fmt.Errorf("membuka koneksi migrasi: %w", err)
	}
	defer sqlDB.Close()

	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("membaca file migrasi: %w", err)
	}

	driver, err := mysqlmigrate.WithInstance(sqlDB, &mysqlmigrate.Config{})
	if err != nil {
		return fmt.Errorf("menyiapkan driver migrasi: %w", err)
	}

	m, err := migrate.NewWithInstance("iofs", source, "mysql", driver)
	if err != nil {
		return fmt.Errorf("menyiapkan migrasi: %w", err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("menjalankan migrasi: %w", err)
	}
	slog.Info("migrasi database selesai")
	return nil
}
