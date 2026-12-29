package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestRateLimitBlocksAfterLimitAndResets(t *testing.T) {
	gin.SetMode(gin.TestMode)

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	limiter := newRateLimiter(2, time.Minute, func() time.Time { return now })

	router := gin.New()
	router.GET("/ping", limiter.middleware(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	request := func(remoteAddr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.RemoteAddr = remoteAddr
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}

	if got := request("10.0.0.1:1234").Code; got != http.StatusOK {
		t.Fatalf("request 1: got %d, want 200", got)
	}
	if got := request("10.0.0.1:1234").Code; got != http.StatusOK {
		t.Fatalf("request 2: got %d, want 200", got)
	}
	blocked := request("10.0.0.1:1234")
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("request 3: got %d, want 429", blocked.Code)
	}
	if blocked.Header().Get("Retry-After") == "" {
		t.Fatal("429 response must include Retry-After")
	}

	// Budgets are per client.
	if got := request("10.0.0.2:1234").Code; got != http.StatusOK {
		t.Fatalf("other client: got %d, want 200", got)
	}

	// A new window restores the budget.
	now = now.Add(time.Minute + time.Second)
	if got := request("10.0.0.1:1234").Code; got != http.StatusOK {
		t.Fatalf("after window: got %d, want 200", got)
	}
}

func TestRateLimitDisabledWhenLimitIsZero(t *testing.T) {
	gin.SetMode(gin.TestMode)

	limiter := newRateLimiter(0, time.Minute, time.Now)
	router := gin.New()
	router.GET("/ping", limiter.middleware(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("request %d: got %d, want 200 when limit is disabled", i+1, res.Code)
		}
	}
}
