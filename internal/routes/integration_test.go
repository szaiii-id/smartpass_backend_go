package routes_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smartpass_api/internal/config"
	"smartpass_api/internal/database"
	"smartpass_api/internal/handler"
	"smartpass_api/internal/models"
	"smartpass_api/internal/repository"
	"smartpass_api/internal/routes"
	"smartpass_api/internal/seeder"
	"smartpass_api/internal/service"
)

var (
	uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`)
	onePixelPNG = mustDecodeBase64("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII=")
)

func TestAPIContract(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 to run MySQL integration tests")
	}

	t.Setenv("APP_ENV", "test")
	t.Setenv("DB_NAME", "smartpass_test")
	t.Setenv("RUN_MIGRATIONS", "false")
	t.Setenv("SEED_DEMO", "false")
	t.Setenv("CORS_ORIGINS", "*")
	t.Setenv("LOG_LEVEL", "error")
	t.Setenv("UPLOAD_DIR", t.TempDir())
	// Rate limiting is covered by middleware unit tests; disabling it keeps
	// this contract test deterministic as logins are added.
	t.Setenv("RATE_LIMIT_LOGIN_PER_MINUTE", "0")
	t.Setenv("RATE_LIMIT_VALIDATE_PER_MINUTE", "0")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	db, err := database.Open(cfg)
	if err != nil {
		t.Fatalf("database: %v", err)
	}
	if err := database.Migrate(cfg); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	resetDatabase(t, db)
	if err := seeder.Seed(db, cfg); err != nil {
		t.Fatalf("seed: %v", err)
	}

	gin.SetMode(gin.TestMode)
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

	router := routes.New(cfg, db, routes.Dependencies{
		Auth:        handler.NewAuthHandler(authService),
		Event:       handler.NewEventHandler(eventService, cfg.Location),
		Order:       handler.NewOrderHandler(orderService, cfg),
		Ticket:      handler.NewTicketHandler(ticketService, cfg.Location),
		Admin:       handler.NewAdminEventHandler(adminService, cfg.Location),
		AdminOrder:  handler.NewAdminOrderHandler(adminService, cfg.Location),
		AdminUser:   handler.NewAdminUserHandler(adminService, cfg.Location),
		AdminReport: handler.NewAdminReportHandler(adminService, cfg.Location),
	}, authRepo)

	server := httptest.NewServer(router)
	defer server.Close()
	client := &apiClient{
		t:      t,
		base:   server.URL,
		client: &http.Client{Timeout: 30 * time.Second},
	}

	customerToken := client.login("customer@smartpass.id", "password123")
	officerToken := client.login("officer@smartpass.id", "password123")
	adminToken := client.login("admin@smartpass.id", "admin123")

	t.Run("login failure and validation", func(t *testing.T) {
		client.expectJSON(http.MethodPost, "/api/v1/login", "", map[string]any{
			"email": "customer@smartpass.id", "password": "wrong",
		}, http.StatusUnauthorized)
		body := client.expectJSON(http.MethodPost, "/api/v1/login", "", map[string]any{
			"email": "customer@smartpass.id",
		}, http.StatusUnprocessableEntity)
		if body["message"] != "Email dan password wajib diisi" {
			t.Fatalf("unexpected validation message: %v", body["message"])
		}
	})

	t.Run("events require auth and enforce roles", func(t *testing.T) {
		body := client.expectJSON(http.MethodGet, "/api/v1/events", "", nil, http.StatusUnauthorized)
		if body["message"] != "Token tidak valid" {
			t.Fatalf("unexpected 401 message: %v", body["message"])
		}

		body = client.expectJSON(http.MethodGet, "/api/v1/events", adminToken, nil, http.StatusForbidden)
		if body["message"] != "Anda tidak memiliki akses" {
			t.Fatalf("unexpected 403 message: %v", body["message"])
		}

		body = client.expectJSON(http.MethodGet, "/api/v1/events", customerToken, nil, http.StatusOK)
		data := body["data"].([]any)
		if len(data) != 8 {
			t.Fatalf("expected 8 seeded events, got %d", len(data))
		}
		first := data[0].(map[string]any)
		if !datePattern.MatchString(first["event_date"].(string)) {
			t.Fatalf("event_date is not in the contract format: %v", first["event_date"])
		}
		if _, ok := first["quota_remaining"]; !ok {
			t.Fatal("quota_remaining missing")
		}

		body = client.expectJSON(http.MethodGet, "/api/v1/events?search=Kuliner", customerToken, nil, http.StatusOK)
		if len(body["data"].([]any)) != 1 {
			t.Fatalf("expected one search result, got %d", len(body["data"].([]any)))
		}
	})

	var orderID float64
	var ticketCode string
	t.Run("order creation and payment", func(t *testing.T) {
		body := client.expectJSON(http.MethodPost, "/api/v1/orders", customerToken, map[string]any{
			"event_id": 7, "quantity": 2,
		}, http.StatusCreated)
		data := body["data"].(map[string]any)
		orderID = data["order_id"].(float64)
		if orderID == 0 {
			t.Fatal("order_id missing")
		}
		if data["total_amount"].(float64) != 700000 {
			t.Fatalf("unexpected total_amount: %v", data["total_amount"])
		}
		if data["status"] != "pending" {
			t.Fatalf("unexpected status: %v", data["status"])
		}

		client.expectPay(orderID, customerToken, "proof", "proof.png", onePixelPNG, http.StatusUnprocessableEntity)
		client.expectPay(orderID, customerToken, "payment_proof", "proof.txt", []byte("not an image"), http.StatusUnprocessableEntity)

		body = client.expectPay(orderID, customerToken, "payment_proof", "proof.png", onePixelPNG, http.StatusOK)
		payData := body["data"].(map[string]any)
		tickets := payData["tickets"].([]any)
		if len(tickets) != 2 {
			t.Fatalf("expected 2 tickets, got %d", len(tickets))
		}
		first := tickets[0].(map[string]any)
		ticketCode = first["ticket_code"].(string)
		if !uuidPattern.MatchString(ticketCode) {
			t.Fatalf("ticket_code is not UUID v4: %s", ticketCode)
		}
		if first["status"] != "paid" {
			t.Fatalf("unexpected ticket status: %v", first["status"])
		}

		client.expectPay(orderID, customerToken, "payment_proof", "proof.png", onePixelPNG, http.StatusUnprocessableEntity)
	})

	t.Run("my tickets includes nested event and null used_at", func(t *testing.T) {
		body := client.expectJSON(http.MethodGet, "/api/v1/my-tickets", customerToken, nil, http.StatusOK)
		tickets := body["data"].([]any)
		found := false
		for _, item := range tickets {
			ticket := item.(map[string]any)
			if ticket["ticket_code"] == ticketCode {
				found = true
				if ticket["used_at"] != nil {
					t.Fatalf("new ticket must have used_at null, got %v", ticket["used_at"])
				}
				event := ticket["event"].(map[string]any)
				if event["title"] == "" || event["location"] == "" {
					t.Fatalf("nested event is incomplete: %v", event)
				}
			}
		}
		if !found {
			t.Fatal("newly issued ticket not found in my-tickets")
		}
	})

	t.Run("validate protects role and is anti-replay", func(t *testing.T) {
		client.expectJSON(http.MethodPost, "/api/v1/tickets/validate", customerToken, map[string]any{
			"ticket_code": ticketCode,
		}, http.StatusForbidden)

		body := client.expectJSON(http.MethodPost, "/api/v1/tickets/validate", officerToken, map[string]any{
			"ticket_code": ticketCode,
		}, http.StatusOK)
		if body["valid"] != true || body["buyer_name"] != "Customer Demo" {
			t.Fatalf("unexpected success payload: %v", body)
		}
		if !datePattern.MatchString(body["checked_in_at"].(string)) {
			t.Fatalf("checked_in_at format: %v", body["checked_in_at"])
		}

		body = client.expectJSON(http.MethodPost, "/api/v1/tickets/validate", officerToken, map[string]any{
			"ticket_code": ticketCode,
		}, http.StatusUnprocessableEntity)
		if body["valid"] != false || body["message"] != "Tiket sudah digunakan" {
			t.Fatalf("unexpected used payload: %v", body)
		}
		if !datePattern.MatchString(body["used_at"].(string)) {
			t.Fatalf("used_at format: %v", body["used_at"])
		}

		body = client.expectJSON(http.MethodPost, "/api/v1/tickets/validate", officerToken, map[string]any{
			"ticket_code": "00000000-0000-4000-8000-000000000000",
		}, http.StatusUnprocessableEntity)
		if body["message"] != "Tiket tidak ditemukan" {
			t.Fatalf("unexpected not-found payload: %v", body)
		}
	})

	t.Run("multi-session logout revokes only the current token", func(t *testing.T) {
		first := client.login("customer@smartpass.id", "password123")
		second := client.login("customer@smartpass.id", "password123")

		client.expectJSON(http.MethodPost, "/api/v1/logout", first, nil, http.StatusOK)
		client.expectJSON(http.MethodGet, "/api/v1/events", first, nil, http.StatusUnauthorized)
		client.expectJSON(http.MethodGet, "/api/v1/events", second, nil, http.StatusOK)
	})

	t.Run("concurrent validation succeeds exactly once", func(t *testing.T) {
		body := client.expectJSON(http.MethodPost, "/api/v1/orders", customerToken, map[string]any{
			"event_id": 6, "quantity": 1,
		}, http.StatusCreated)
		order := body["data"].(map[string]any)["order_id"].(float64)
		body = client.expectPay(order, customerToken, "payment_proof", "proof.png", onePixelPNG, http.StatusOK)
		code := body["data"].(map[string]any)["tickets"].([]any)[0].(map[string]any)["ticket_code"].(string)

		const workers = 10
		var success atomic.Int32
		var used atomic.Int32
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				resp, _ := client.json(http.MethodPost, "/api/v1/tickets/validate", officerToken, map[string]any{
					"ticket_code": code,
				})
				switch resp.StatusCode {
				case http.StatusOK:
					success.Add(1)
				case http.StatusUnprocessableEntity:
					used.Add(1)
				}
			}()
		}
		wg.Wait()

		if success.Load() != 1 {
			t.Fatalf("expected exactly one successful scan, got %d", success.Load())
		}
		if used.Load() != workers-1 {
			t.Fatalf("expected %d rejected scans, got %d", workers-1, used.Load())
		}
	})

	t.Run("admin events enforce role, pagination and CRUD", func(t *testing.T) {
		client.expectJSON(http.MethodGet, "/api/v1/admin/events", customerToken, nil, http.StatusForbidden)
		client.expectJSON(http.MethodGet, "/api/v1/admin/events", officerToken, nil, http.StatusForbidden)

		body := client.expectJSON(http.MethodGet, "/api/v1/admin/events?page=1&per_page=2", adminToken, nil, http.StatusOK)
		meta := body["meta"].(map[string]any)
		if meta["per_page"].(float64) != 2 || len(body["data"].([]any)) != 2 {
			t.Fatalf("unexpected pagination: %v", meta)
		}
		if meta["total"].(float64) < 8 {
			t.Fatalf("unexpected total: %v", meta["total"])
		}

		body = client.expectJSON(http.MethodPost, "/api/v1/admin/events", adminToken, map[string]any{
			"title": "Event Admin Baru", "event_date": "2027-03-01 10:00:00",
			"location": "Aula Test", "price": 50000, "quota": 10,
		}, http.StatusCreated)
		created := body["data"].(map[string]any)
		eventID := created["id"].(float64)
		if created["quota_remaining"].(float64) != 10 {
			t.Fatalf("quota_remaining must equal quota on create: %v", created)
		}

		client.expectJSON(http.MethodPost, "/api/v1/admin/events", adminToken, map[string]any{
			"title": "x",
		}, http.StatusUnprocessableEntity)
		client.expectJSON(http.MethodPost, "/api/v1/admin/events", adminToken, map[string]any{
			"title": "Harga Salah", "event_date": "2027-03-01 10:00:00",
			"location": "Aula Test", "price": -1, "quota": 10,
		}, http.StatusUnprocessableEntity)

		path := fmt.Sprintf("/api/v1/admin/events/%.0f", eventID)
		body = client.expectJSON(http.MethodPatch, path, adminToken, map[string]any{
			"title": "Event Admin Edit", "quota": 5,
		}, http.StatusOK)
		edited := body["data"].(map[string]any)
		if edited["title"] != "Event Admin Edit" || edited["quota"].(float64) != 5 {
			t.Fatalf("unexpected edited event: %v", edited)
		}
		client.expectJSON(http.MethodPatch, path, adminToken, map[string]any{}, http.StatusUnprocessableEntity)

		// Event 7 already has paid orders: quota cannot drop below sold and it
		// cannot be deleted.
		client.expectJSON(http.MethodPatch, "/api/v1/admin/events/7", adminToken, map[string]any{"quota": 1}, http.StatusUnprocessableEntity)
		client.expectJSON(http.MethodDelete, "/api/v1/admin/events/7", adminToken, nil, http.StatusConflict)

		client.expectJSON(http.MethodDelete, path, adminToken, nil, http.StatusOK)
		client.expectJSON(http.MethodDelete, path, adminToken, nil, http.StatusNotFound)

		var auditCount int64
		if err := db.Model(&models.AdminAuditLog{}).Count(&auditCount).Error; err != nil {
			t.Fatalf("count audit: %v", err)
		}
		if auditCount < 3 {
			t.Fatalf("expected audit rows for create/update/delete, got %d", auditCount)
		}
	})

	t.Run("payment proof is admin-only", func(t *testing.T) {
		const name = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa.png"
		if err := os.WriteFile(filepath.Join(cfg.UploadDir, name), onePixelPNG, 0o600); err != nil {
			t.Fatalf("write proof: %v", err)
		}

		client.expectJSON(http.MethodGet, "/uploads/proofs/"+name, "", nil, http.StatusUnauthorized)
		client.expectJSON(http.MethodGet, "/uploads/proofs/"+name, customerToken, nil, http.StatusForbidden)

		req, err := http.NewRequest(http.MethodGet, server.URL+"/uploads/proofs/"+name, nil)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+adminToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("get proof: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		raw, err := io.ReadAll(resp.Body)
		if err != nil || !bytes.Equal(raw, onePixelPNG) {
			t.Fatalf("proof bytes differ (err=%v)", err)
		}
	})

	t.Run("deactivated user cannot log in or reuse a token", func(t *testing.T) {
		token := client.login("budi@smartpass.id", "password123")
		if err := db.Model(&models.User{}).
			Where("email = ?", "budi@smartpass.id").
			Update("is_active", false).Error; err != nil {
			t.Fatalf("deactivate: %v", err)
		}
		defer func() {
			_ = db.Model(&models.User{}).
				Where("email = ?", "budi@smartpass.id").
				Update("is_active", true).Error
		}()

		client.expectJSON(http.MethodPost, "/api/v1/login", "", map[string]any{
			"email": "budi@smartpass.id", "password": "password123",
		}, http.StatusForbidden)
		client.expectJSON(http.MethodGet, "/api/v1/events", token, nil, http.StatusUnauthorized)
	})

	t.Run("admin order verification and rejection", func(t *testing.T) {
		client.expectJSON(http.MethodGet, "/api/v1/admin/orders", customerToken, nil, http.StatusForbidden)

		body := client.expectJSON(http.MethodGet, "/api/v1/admin/orders?payment_status=unverified", adminToken, nil, http.StatusOK)
		if _, ok := body["meta"].(map[string]any); !ok {
			t.Fatalf("meta missing: %v", body)
		}

		path := fmt.Sprintf("/api/v1/admin/orders/%.0f/verify", orderID)
		client.expectJSON(http.MethodPost, path, adminToken, map[string]any{"decision": "maybe"}, http.StatusUnprocessableEntity)

		body = client.expectJSON(http.MethodGet, fmt.Sprintf("/api/v1/admin/orders/%.0f", orderID), adminToken, nil, http.StatusOK)
		if body["data"].(map[string]any)["payment_status"] != "unverified" {
			t.Fatalf("unexpected payment_status: %v", body["data"])
		}

		body = client.expectJSON(http.MethodPost, path, adminToken, map[string]any{"decision": "approve"}, http.StatusOK)
		if body["data"].(map[string]any)["payment_status"] != "verified" {
			t.Fatalf("payment not verified: %v", body["data"])
		}
		client.expectJSON(http.MethodPost, path, adminToken, map[string]any{"decision": "approve"}, http.StatusUnprocessableEntity)
		// One of this order's tickets was already scanned, so it cannot be rejected.
		client.expectJSON(http.MethodPost, path, adminToken, map[string]any{"decision": "reject"}, http.StatusConflict)
	})

	t.Run("rejecting an order restores quota", func(t *testing.T) {
		quota := func() float64 {
			body := client.expectJSON(http.MethodGet, "/api/v1/admin/events?search=Seminar%20Teknologi", adminToken, nil, http.StatusOK)
			return body["data"].([]any)[0].(map[string]any)["quota_remaining"].(float64)
		}
		before := quota()

		body := client.expectJSON(http.MethodPost, "/api/v1/orders", customerToken, map[string]any{
			"event_id": 5, "quantity": 1,
		}, http.StatusCreated)
		order := body["data"].(map[string]any)["order_id"].(float64)
		client.expectPay(order, customerToken, "payment_proof", "proof.png", onePixelPNG, http.StatusOK)

		body = client.expectJSON(http.MethodPost, fmt.Sprintf("/api/v1/admin/orders/%.0f/verify", order), adminToken, map[string]any{
			"decision": "reject", "note": "Bukti tidak jelas",
		}, http.StatusOK)
		if body["data"].(map[string]any)["status"] != "cancelled" {
			t.Fatalf("order not cancelled: %v", body["data"])
		}
		if after := quota(); after != before {
			t.Fatalf("quota not restored: before %v after %v", before, after)
		}
	})

	createTestEvent := func(title string, quota int) uint64 {
		t.Helper()
		body := client.expectJSON(http.MethodPost, "/api/v1/admin/events", adminToken, map[string]any{
			"title": title, "event_date": "2027-03-01 10:00:00",
			"location": "Aula Hold", "price": 50000, "quota": quota,
		}, http.StatusCreated)
		return uint64(body["data"].(map[string]any)["id"].(float64))
	}
	eventQuota := func(title string) float64 {
		t.Helper()
		body := client.expectJSON(http.MethodGet, "/api/v1/admin/events?search="+url.QueryEscape(title), adminToken, nil, http.StatusOK)
		return body["data"].([]any)[0].(map[string]any)["quota_remaining"].(float64)
	}
	expireOrderInDB := func(orderID uint64) {
		t.Helper()
		past := time.Now().In(cfg.Location).Add(-time.Minute)
		if err := db.Model(&models.Order{}).Where("id = ?", orderID).Update("expires_at", past).Error; err != nil {
			t.Fatalf("expire order: %v", err)
		}
	}

	t.Run("order creation holds quota and payment does not decrement again", func(t *testing.T) {
		const title = "Event Hold Atomic"
		eventID := createTestEvent(title, 3)

		body := client.expectJSON(http.MethodPost, "/api/v1/orders", customerToken, map[string]any{
			"event_id": eventID, "quantity": 2,
		}, http.StatusCreated)
		order := body["data"].(map[string]any)["order_id"].(float64)
		if got := eventQuota(title); got != 1 {
			t.Fatalf("quota must drop at order creation: got %v, want 1", got)
		}

		client.expectJSON(http.MethodPost, "/api/v1/orders", customerToken, map[string]any{
			"event_id": eventID, "quantity": 2,
		}, http.StatusUnprocessableEntity)

		client.expectPay(order, customerToken, "payment_proof", "proof.png", onePixelPNG, http.StatusOK)
		if got := eventQuota(title); got != 1 {
			t.Fatalf("payment must not decrement quota again: got %v, want 1", got)
		}
	})

	t.Run("concurrent order creation never oversells", func(t *testing.T) {
		const (
			title   = "Event Hold Race"
			quota   = 3
			workers = 10
		)
		eventID := createTestEvent(title, quota)

		statuses := make(chan int, workers)
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				statuses <- client.createOrderStatus(customerToken, eventID, 1)
			}()
		}
		wg.Wait()
		close(statuses)

		created, rejected := 0, 0
		for status := range statuses {
			switch status {
			case http.StatusCreated:
				created++
			case http.StatusUnprocessableEntity:
				rejected++
			default:
				t.Fatalf("unexpected create status: %d", status)
			}
		}
		if created != quota || rejected != workers-quota {
			t.Fatalf("created=%d rejected=%d, want %d/%d", created, rejected, quota, workers-quota)
		}
		if got := eventQuota(title); got != 0 {
			t.Fatalf("quota_remaining = %v, want 0", got)
		}
	})

	t.Run("expired pending order cannot be paid and releases quota", func(t *testing.T) {
		const title = "Event Hold Expired"
		eventID := createTestEvent(title, 1)

		body := client.expectJSON(http.MethodPost, "/api/v1/orders", customerToken, map[string]any{
			"event_id": eventID, "quantity": 1,
		}, http.StatusCreated)
		order := uint64(body["data"].(map[string]any)["order_id"].(float64))
		if got := eventQuota(title); got != 0 {
			t.Fatalf("quota must be held: got %v, want 0", got)
		}

		expireOrderInDB(order)
		body = client.expectPay(float64(order), customerToken, "payment_proof", "proof.png", onePixelPNG, http.StatusUnprocessableEntity)
		if body["message"] != "Order sudah kedaluwarsa, silakan buat pesanan baru" || body["code"] != "ORDER_EXPIRED" {
			t.Fatalf("unexpected expired payload: %v", body)
		}
		if got := eventQuota(title); got != 1 {
			t.Fatalf("expired order must release quota: got %v, want 1", got)
		}
		body = client.expectJSON(http.MethodGet, fmt.Sprintf("/api/v1/admin/orders/%d", order), adminToken, nil, http.StatusOK)
		if body["data"].(map[string]any)["status"] != "expired" {
			t.Fatalf("order status = %v, want expired", body["data"].(map[string]any)["status"])
		}
	})

	t.Run("expiry sweeper releases lapsed holds idempotently", func(t *testing.T) {
		const title = "Event Hold Sweeper"
		eventID := createTestEvent(title, 2)

		body := client.expectJSON(http.MethodPost, "/api/v1/orders", customerToken, map[string]any{
			"event_id": eventID, "quantity": 2,
		}, http.StatusCreated)
		order := uint64(body["data"].(map[string]any)["order_id"].(float64))
		if got := eventQuota(title); got != 0 {
			t.Fatalf("quota must be held: got %v, want 0", got)
		}

		expireOrderInDB(order)
		now := time.Now().In(cfg.Location)
		released, err := orderRepo.ReleaseExpired(context.Background(), now)
		if err != nil {
			t.Fatalf("ReleaseExpired: %v", err)
		}
		if released != 1 {
			t.Fatalf("released = %d, want 1", released)
		}
		if got := eventQuota(title); got != 2 {
			t.Fatalf("quota_remaining = %v, want 2", got)
		}
		body = client.expectJSON(http.MethodGet, fmt.Sprintf("/api/v1/admin/orders/%d", order), adminToken, nil, http.StatusOK)
		if body["data"].(map[string]any)["status"] != "expired" {
			t.Fatalf("order status = %v, want expired", body["data"].(map[string]any)["status"])
		}

		released, err = orderRepo.ReleaseExpired(context.Background(), now)
		if err != nil {
			t.Fatalf("second ReleaseExpired: %v", err)
		}
		if released != 0 {
			t.Fatalf("second sweep released = %d, want 0", released)
		}
		if got := eventQuota(title); got != 2 {
			t.Fatalf("second sweep changed quota: got %v, want 2", got)
		}
	})

	t.Run("admin users update revokes sessions and guards itself", func(t *testing.T) {
		client.expectJSON(http.MethodGet, "/api/v1/admin/users", customerToken, nil, http.StatusForbidden)

		body := client.expectJSON(http.MethodGet, "/api/v1/admin/users?search=budi@smartpass.id", adminToken, nil, http.StatusOK)
		users := body["data"].([]any)
		if len(users) != 1 {
			t.Fatalf("expected one user, got %d", len(users))
		}
		budiID := users[0].(map[string]any)["id"].(float64)
		path := fmt.Sprintf("/api/v1/admin/users/%.0f", budiID)

		budiToken := client.login("budi@smartpass.id", "password123")
		body = client.expectJSON(http.MethodPatch, path, adminToken, map[string]any{"is_active": false}, http.StatusOK)
		if body["data"].(map[string]any)["is_active"] != false {
			t.Fatalf("user not deactivated: %v", body["data"])
		}
		client.expectJSON(http.MethodGet, "/api/v1/events", budiToken, nil, http.StatusUnauthorized)
		client.expectJSON(http.MethodPost, "/api/v1/login", "", map[string]any{
			"email": "budi@smartpass.id", "password": "password123",
		}, http.StatusForbidden)

		client.expectJSON(http.MethodPatch, path, adminToken, map[string]any{"is_active": true}, http.StatusOK)
		client.expectJSON(http.MethodPatch, path, adminToken, map[string]any{"role": "superuser"}, http.StatusUnprocessableEntity)

		body = client.expectJSON(http.MethodGet, "/api/v1/admin/users?search=admin@smartpass.id", adminToken, nil, http.StatusOK)
		adminID := body["data"].([]any)[0].(map[string]any)["id"].(float64)
		client.expectJSON(http.MethodPatch, fmt.Sprintf("/api/v1/admin/users/%.0f", adminID), adminToken, map[string]any{"is_active": false}, http.StatusConflict)
	})

	t.Run("admin sales report", func(t *testing.T) {
		body := client.expectJSON(http.MethodGet, "/api/v1/admin/reports/sales", adminToken, nil, http.StatusOK)
		totals := body["totals"].(map[string]any)
		if totals["orders"].(float64) < 1 || totals["revenue"].(float64) <= 0 {
			t.Fatalf("unexpected totals: %v", totals)
		}
		if len(body["events"].([]any)) < 1 {
			t.Fatal("expected at least one event row")
		}
		client.expectJSON(http.MethodGet, "/api/v1/admin/reports/sales?from=bad", adminToken, nil, http.StatusUnprocessableEntity)
	})
}

func resetDatabase(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Exec("SET FOREIGN_KEY_CHECKS = 0").Error; err != nil {
		t.Fatalf("disable fk: %v", err)
	}
	for _, table := range []string{"admin_audit_logs", "tickets", "orders", "events", "api_tokens", "users"} {
		if err := db.Exec("TRUNCATE TABLE " + table).Error; err != nil {
			t.Fatalf("truncate %s: %v", table, err)
		}
	}
	if err := db.Exec("SET FOREIGN_KEY_CHECKS = 1").Error; err != nil {
		t.Fatalf("enable fk: %v", err)
	}
}

type apiClient struct {
	t      *testing.T
	base   string
	client *http.Client
}

func (a *apiClient) login(email, password string) string {
	a.t.Helper()
	body := a.expectJSON(http.MethodPost, "/api/v1/login", "", map[string]any{
		"email": email, "password": password,
	}, http.StatusOK)
	token, _ := body["token"].(string)
	if token == "" {
		a.t.Fatalf("login %s returned an empty token", email)
	}
	return token
}

func (a *apiClient) expectJSON(method, path, token string, payload any, status int) map[string]any {
	a.t.Helper()
	resp, body := a.json(method, path, token, payload)
	a.checkStatus(resp, body, status)
	return body
}

// createOrderStatus is safe to call from goroutines: it never touches
// testing.T and reports transport failures as status 0.
func (a *apiClient) createOrderStatus(token string, eventID uint64, quantity int) int {
	payload, err := json.Marshal(map[string]any{"event_id": eventID, "quantity": quantity})
	if err != nil {
		return 0
	}
	req, err := http.NewRequest(http.MethodPost, a.base+"/api/v1/orders", bytes.NewReader(payload))
	if err != nil {
		return 0
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := a.client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func (a *apiClient) expectPay(orderID float64, token, field, filename string, content []byte, status int) map[string]any {
	a.t.Helper()
	resp, body := a.pay(orderID, token, field, filename, content)
	a.checkStatus(resp, body, status)
	return body
}

func (a *apiClient) json(method, path, token string, payload any) (*http.Response, map[string]any) {
	a.t.Helper()
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			a.t.Fatalf("marshal request: %v", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, a.base+path, body)
	if err != nil {
		a.t.Fatalf("create request: %v", err)
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return a.do(req)
}

func (a *apiClient) pay(orderID float64, token, field, filename string, content []byte) (*http.Response, map[string]any) {
	a.t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		a.t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		a.t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		a.t.Fatalf("close multipart: %v", err)
	}

	req, err := http.NewRequest(
		http.MethodPost,
		fmt.Sprintf("%s/api/v1/orders/%.0f/pay", a.base, orderID),
		&buf,
	)
	if err != nil {
		a.t.Fatalf("create pay request: %v", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return a.do(req)
}

func (a *apiClient) do(req *http.Request) (*http.Response, map[string]any) {
	a.t.Helper()
	resp, err := a.client.Do(req)
	if err != nil {
		a.t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		a.t.Fatalf("read response: %v", err)
	}
	var body map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			a.t.Fatalf("decode response %s: %v (%s)", req.URL.Path, err, raw)
		}
	}
	return resp, body
}

func (a *apiClient) checkStatus(resp *http.Response, body map[string]any, status int) {
	a.t.Helper()
	if resp.StatusCode != status {
		a.t.Fatalf("expected status %d, got %d: %v", status, resp.StatusCode, body)
	}
}

func mustDecodeBase64(value string) []byte {
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		panic(err)
	}
	return decoded
}
