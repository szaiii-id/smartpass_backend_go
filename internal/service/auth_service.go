package service

import (
	"context"
	"errors"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"smartpass_api/internal/apperr"
	"smartpass_api/internal/models"
	"smartpass_api/internal/repository"
	"smartpass_api/internal/security"
)

type LoginResult struct {
	Token string
	User  *models.User
}

type AuthService interface {
	Login(ctx context.Context, email, password string) (*LoginResult, error)
	Logout(ctx context.Context, tokenHash string) error
}

type authService struct {
	repo repository.AuthRepository
	loc  *time.Location
	ttl  time.Duration
}

func NewAuthService(repo repository.AuthRepository, loc *time.Location, ttl time.Duration) AuthService {
	return &authService{repo: repo, loc: loc, ttl: ttl}
}

func (s *authService) Login(ctx context.Context, email, password string) (*LoginResult, error) {
	user, err := s.repo.FindUserByEmail(ctx, email)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Do not reveal whether the email exists.
		return nil, apperr.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, apperr.ErrInvalidCredentials
	}
	if !user.IsActive {
		return nil, apperr.ErrUserInactive
	}

	raw, hash, err := security.NewToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().In(s.loc)
	token := &models.ApiToken{
		UserID:    user.ID,
		TokenHash: hash,
		ExpiresAt: now.Add(s.ttl),
		CreatedAt: now,
	}
	if err := s.repo.CreateToken(ctx, token); err != nil {
		return nil, err
	}
	return &LoginResult{Token: raw, User: user}, nil
}

func (s *authService) Logout(ctx context.Context, tokenHash string) error {
	return s.repo.DeleteToken(ctx, tokenHash)
}
