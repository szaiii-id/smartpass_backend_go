package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all runtime configuration. Values are read once at startup so
// the rest of the application never depends on os.Getenv directly.
type Config struct {
	AppEnv string
	Port   string

	DBHost string
	DBPort string
	DBUser string
	DBPass string
	DBName string

	UploadDir      string
	MaxUploadBytes int64
	CORSOrigins    []string
	LogLevel       slog.Level
	// TrustedProxies lists reverse-proxy IPs/CIDRs whose X-Forwarded-For is
	// honored. Empty means the direct peer address is used.
	TrustedProxies []string

	// TokenTTL is how long a bearer token stays valid after login.
	TokenTTL time.Duration
	// OrderHold is how long a pending order holds event quota before it is
	// expired and the quota is released.
	OrderHold time.Duration
	// Rate limits (requests per minute) for the authentication and
	// ticket-validation endpoints. Zero disables the limit.
	RateLimitLogin    int
	RateLimitValidate int

	RunMigrations bool
	SeedDemo      bool

	Location *time.Location
}

// Load reads .env (if present) and environment variables, then validates the
// result. It fails fast when a value would make the server unusable.
func Load() (*Config, error) {
	_ = godotenv.Load()

	loc, err := time.LoadLocation(getenv("APP_TIMEZONE", "Asia/Jakarta"))
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}
	time.Local = loc

	cfg := &Config{
		AppEnv:            getenv("APP_ENV", "development"),
		Port:              getenv("PORT", "8000"),
		DBHost:            getenv("DB_HOST", "127.0.0.1"),
		DBPort:            getenv("DB_PORT", "3306"),
		DBUser:            getenv("DB_USER", "smartpass"),
		DBPass:            getenv("DB_PASS", "smartpass"),
		DBName:            getenv("DB_NAME", "smartpass"),
		UploadDir:         getenv("UPLOAD_DIR", "uploads/proofs"),
		MaxUploadBytes:    int64(getenvInt("MAX_UPLOAD_MB", 5)) * 1024 * 1024,
		CORSOrigins:       splitCSV(getenv("CORS_ORIGINS", "*")),
		TrustedProxies:    splitCSV(getenv("TRUSTED_PROXIES", "")),
		LogLevel:          parseLogLevel(getenv("LOG_LEVEL", "info")),
		TokenTTL:          time.Duration(getenvInt("TOKEN_TTL_HOURS", 168)) * time.Hour,
		OrderHold:         time.Duration(getenvInt("ORDER_HOLD_MINUTES", 15)) * time.Minute,
		RateLimitLogin:    getenvInt("RATE_LIMIT_LOGIN_PER_MINUTE", 10),
		RateLimitValidate: getenvInt("RATE_LIMIT_VALIDATE_PER_MINUTE", 60),
		RunMigrations:     getenvBool("RUN_MIGRATIONS", true),
		SeedDemo:          getenvBool("SEED_DEMO", false),
		Location:          loc,
	}

	if _, err := strconv.Atoi(cfg.Port); err != nil {
		return nil, fmt.Errorf("PORT harus berupa angka: %q", cfg.Port)
	}
	if cfg.DBName == "" || cfg.DBUser == "" {
		return nil, fmt.Errorf("DB_NAME dan DB_USER wajib diisi")
	}
	if cfg.MaxUploadBytes <= 0 {
		return nil, fmt.Errorf("MAX_UPLOAD_MB harus lebih besar dari 0")
	}
	if cfg.TokenTTL <= 0 {
		return nil, fmt.Errorf("TOKEN_TTL_HOURS harus lebih besar dari 0")
	}
	if cfg.OrderHold <= 0 {
		return nil, fmt.Errorf("ORDER_HOLD_MINUTES harus lebih besar dari 0")
	}
	if cfg.RateLimitLogin < 0 || cfg.RateLimitValidate < 0 {
		return nil, fmt.Errorf("batas rate limit tidak boleh negatif")
	}
	for _, proxy := range cfg.TrustedProxies {
		if net.ParseIP(proxy) != nil {
			continue
		}
		if _, _, err := net.ParseCIDR(proxy); err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES tidak valid: %q", proxy)
		}
	}
	return cfg, nil
}

func (c *Config) IsProduction() bool {
	return strings.EqualFold(c.AppEnv, "production")
}

// DSN builds the go-sql-driver/mysql connection string used by GORM.
func (c *Config) DSN() string {
	return c.dsn(false)
}

// MigrationDSN adds multiStatements for the migration runner only.
func (c *Config) MigrationDSN() string {
	return c.dsn(true)
}

func (c *Config) dsn(multiStatements bool) string {
	extra := ""
	if multiStatements {
		extra = "&multiStatements=true"
	}
	return fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=%s&timeout=5s&readTimeout=10s&writeTimeout=10s%s",
		c.DBUser,
		c.DBPass,
		c.DBHost,
		c.DBPort,
		c.DBName,
		url.QueryEscape(c.Location.String()),
		extra,
	)
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	v, err := strconv.Atoi(getenv(key, strconv.Itoa(fallback)))
	if err != nil {
		return fallback
	}
	return v
}

func getenvBool(key string, fallback bool) bool {
	v, err := strconv.ParseBool(getenv(key, strconv.FormatBool(fallback)))
	if err != nil {
		return fallback
	}
	return v
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseLogLevel(v string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
