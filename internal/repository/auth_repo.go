package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"smartpass_api/internal/models"
)

type authRepository struct {
	db *gorm.DB
}

func NewAuthRepository(db *gorm.DB) AuthRepository {
	return &authRepository{db: db}
}

func (r *authRepository) FindUserByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	if err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *authRepository) CreateToken(ctx context.Context, token *models.ApiToken) error {
	return r.db.WithContext(ctx).Create(token).Error
}

func (r *authRepository) FindToken(ctx context.Context, tokenHash string) (*models.ApiToken, error) {
	var token models.ApiToken
	if err := r.db.WithContext(ctx).
		Preload("User").
		Where("token_hash = ?", tokenHash).
		First(&token).Error; err != nil {
		return nil, err
	}
	return &token, nil
}

func (r *authRepository) TouchToken(ctx context.Context, id uint64, at time.Time) error {
	return r.db.WithContext(ctx).
		Model(&models.ApiToken{}).
		Where("id = ?", id).
		Update("last_used_at", at).Error
}

func (r *authRepository) DeleteToken(ctx context.Context, tokenHash string) error {
	return r.db.WithContext(ctx).
		Where("token_hash = ?", tokenHash).
		Delete(&models.ApiToken{}).Error
}
