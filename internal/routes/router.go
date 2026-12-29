package routes

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smartpass_api/internal/config"
	"smartpass_api/internal/handler"
	"smartpass_api/internal/httpx"
	"smartpass_api/internal/middleware"
	"smartpass_api/internal/repository"
)

type Dependencies struct {
	Auth        *handler.AuthHandler
	Event       *handler.EventHandler
	Order       *handler.OrderHandler
	Ticket      *handler.TicketHandler
	Admin       *handler.AdminEventHandler
	AdminOrder  *handler.AdminOrderHandler
	AdminUser   *handler.AdminUserHandler
	AdminReport *handler.AdminReportHandler
}

var proofFilePattern = regexp.MustCompile(`^[a-f0-9-]+\.(jpg|jpeg|png|webp|gif)$`)

// New builds the complete Gin engine. It is exported so integration tests can
// mount the exact same router as production.
func New(
	cfg *config.Config,
	db *gorm.DB,
	deps Dependencies,
	authRepo repository.AuthRepository,
) *gin.Engine {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.RedirectTrailingSlash = false
	router.RedirectFixedPath = false
	router.MaxMultipartMemory = 8 << 20
	trustedProxies := cfg.TrustedProxies
	if len(trustedProxies) == 0 {
		trustedProxies = nil // trust no proxy: ClientIP is the direct peer
	}
	// Entries are validated by config.Load.
	_ = router.SetTrustedProxies(trustedProxies)

	router.Use(
		middleware.RequestID(),
		middleware.Logger(),
		middleware.Recovery(),
		middleware.SecurityHeaders(),
		middleware.CORS(cfg.CORSOrigins),
		middleware.BodyLimit(cfg.MaxUploadBytes+2*1024*1024),
	)

	router.GET("/healthz", health(db))
	// Proofs contain personal payment data, so they are served to admins only.
	// The admin web proxies this endpoint instead of exposing the path.
	router.GET(
		"/uploads/proofs/:filename",
		middleware.Auth(authRepo, cfg.Location),
		middleware.RequireRoles("admin"),
		serveProof(cfg),
	)

	api := router.Group("/api/v1")
	api.POST("/login", middleware.RateLimit(cfg.RateLimitLogin, time.Minute), deps.Auth.Login)

	authenticated := api.Group("")
	authenticated.Use(middleware.Auth(authRepo, cfg.Location))
	{
		authenticated.POST("/logout", deps.Auth.Logout)
		authenticated.GET("/events", middleware.RequireRoles("customer", "officer"), deps.Event.List)
		authenticated.POST("/orders", middleware.RequireRoles("customer"), deps.Order.Create)
		authenticated.POST("/orders/:id/pay", middleware.RequireRoles("customer"), deps.Order.Pay)
		authenticated.GET("/my-tickets", middleware.RequireRoles("customer"), deps.Ticket.MyTickets)
		authenticated.POST(
			"/tickets/validate",
			middleware.RequireRoles("officer"),
			middleware.RateLimit(cfg.RateLimitValidate, time.Minute),
			deps.Ticket.Validate,
		)
	}

	admin := authenticated.Group("/admin")
	admin.Use(middleware.RequireRoles("admin"))
	{
		admin.GET("/events", deps.Admin.List)
		admin.POST("/events", deps.Admin.Create)
		admin.PATCH("/events/:id", deps.Admin.Update)
		admin.DELETE("/events/:id", deps.Admin.Delete)

		admin.GET("/orders", deps.AdminOrder.List)
		admin.GET("/orders/:id", deps.AdminOrder.Detail)
		admin.POST("/orders/:id/verify", deps.AdminOrder.Verify)

		admin.GET("/users", deps.AdminUser.List)
		admin.PATCH("/users/:id", deps.AdminUser.Update)

		admin.GET("/reports/sales", deps.AdminReport.Sales)
	}

	router.NoRoute(func(c *gin.Context) {
		httpx.Error(c, http.StatusNotFound, "Endpoint tidak ditemukan")
	})
	router.NoMethod(func(c *gin.Context) {
		httpx.Error(c, http.StatusMethodNotAllowed, "Method tidak diizinkan")
	})

	return router
}

func health(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "down"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := sqlDB.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}

func serveProof(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		name := c.Param("filename")
		if !proofFilePattern.MatchString(name) {
			httpx.Error(c, http.StatusNotFound, "File tidak ditemukan")
			return
		}
		path := filepath.Join(cfg.UploadDir, name)
		if _, err := os.Stat(path); err != nil {
			httpx.Error(c, http.StatusNotFound, "File tidak ditemukan")
			return
		}
		c.Header("Cache-Control", "private, max-age=3600")
		c.File(path)
	}
}
