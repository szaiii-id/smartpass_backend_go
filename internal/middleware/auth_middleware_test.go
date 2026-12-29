package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smartpass_api/internal/models"
	"smartpass_api/internal/security"
)

type fakeAuthRepository struct {
	token   *models.ApiToken
	findErr error

	touched bool
	deleted []string
}

func (f *fakeAuthRepository) FindUserByEmail(context.Context, string) (*models.User, error) {
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeAuthRepository) CreateToken(context.Context, *models.ApiToken) error {
	return nil
}

func (f *fakeAuthRepository) FindToken(context.Context, string) (*models.ApiToken, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	return f.token, nil
}

func (f *fakeAuthRepository) TouchToken(context.Context, uint64, time.Time) error {
	f.touched = true
	return nil
}

func (f *fakeAuthRepository) DeleteToken(_ context.Context, hash string) error {
	f.deleted = append(f.deleted, hash)
	return nil
}

func authRequest(router *gin.Engine, header string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/private", nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	return res
}

func TestAuthMiddlewareRejectsExpiredToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const raw = "expired-token"
	hash := security.HashToken(raw)
	repo := &fakeAuthRepository{token: &models.ApiToken{
		ID:        1,
		TokenHash: hash,
		ExpiresAt: time.Now().Add(-time.Minute),
		User:      models.User{ID: 7, Role: "customer", IsActive: true},
	}}

	router := gin.New()
	router.GET("/private", Auth(repo, time.UTC), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	res := authRequest(router, "Bearer "+raw)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", res.Code)
	}
	if len(repo.deleted) != 1 || repo.deleted[0] != hash {
		t.Fatalf("expired token must be deleted once, got %v", repo.deleted)
	}
	if repo.touched {
		t.Fatal("expired token must not update last_used_at")
	}
}

func TestAuthMiddlewareAcceptsValidToken(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const raw = "valid-token"
	hash := security.HashToken(raw)
	repo := &fakeAuthRepository{token: &models.ApiToken{
		ID:        2,
		TokenHash: hash,
		ExpiresAt: time.Now().Add(time.Hour),
		User:      models.User{ID: 9, Role: "officer", IsActive: true},
	}}

	router := gin.New()
	router.GET("/private", Auth(repo, time.UTC), func(c *gin.Context) {
		user := CurrentUser(c)
		if user == nil || user.ID != 9 {
			c.Status(http.StatusInternalServerError)
			return
		}
		if CurrentTokenHash(c) != hash {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusOK)
	})

	res := authRequest(router, "Bearer "+raw)

	if res.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", res.Code)
	}
	if !repo.touched {
		t.Fatal("valid token must update last_used_at")
	}
	if len(repo.deleted) != 0 {
		t.Fatalf("valid token must not be deleted, got %v", repo.deleted)
	}
}

func TestAuthMiddlewareRejectsMissingHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repo := &fakeAuthRepository{}
	router := gin.New()
	router.GET("/private", Auth(repo, time.UTC), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	if res := authRequest(router, ""); res.Code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", res.Code)
	}
}
