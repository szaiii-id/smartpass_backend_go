package service

import (
	"context"
	"errors"
	"mime/multipart"
	"time"

	"gorm.io/gorm"

	"smartpass_api/internal/apperr"
	"smartpass_api/internal/config"
	"smartpass_api/internal/models"
	"smartpass_api/internal/repository"
)

const maxTicketsPerOrder = 100

type OrderService interface {
	Create(ctx context.Context, userID, eventID uint64, quantity int) (*models.Order, error)
	Pay(ctx context.Context, userID, orderID uint64, file *multipart.FileHeader) (*models.Order, []models.Ticket, error)
}

type orderService struct {
	repo      repository.OrderRepository
	eventRepo repository.EventRepository
	cfg       *config.Config
	loc       *time.Location
}

func NewOrderService(
	repo repository.OrderRepository,
	eventRepo repository.EventRepository,
	cfg *config.Config,
	loc *time.Location,
) OrderService {
	return &orderService{repo: repo, eventRepo: eventRepo, cfg: cfg, loc: loc}
}

func (s *orderService) Create(ctx context.Context, userID, eventID uint64, quantity int) (*models.Order, error) {
	if quantity < 1 || quantity > maxTicketsPerOrder {
		return nil, apperr.ErrInvalidQuantity
	}

	event, err := s.eventRepo.FindByID(ctx, eventID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	if event.QuotaRemaining < quantity {
		return nil, apperr.ErrQuotaExceeded
	}

	now := time.Now().In(s.loc)
	expiresAt := now.Add(s.cfg.OrderHold)
	order := &models.Order{
		UserID:      userID,
		EventID:     eventID,
		Quantity:    quantity,
		TotalAmount: event.Price * int64(quantity),
		Status:      "pending",
		ExpiresAt:   &expiresAt,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.repo.Create(ctx, order); err != nil {
		return nil, err
	}
	return order, nil
}

func (s *orderService) Pay(
	ctx context.Context,
	userID, orderID uint64,
	file *multipart.FileHeader,
) (*models.Order, []models.Ticket, error) {
	proofPath, err := savePaymentProof(file, s.cfg)
	if err != nil {
		return nil, nil, err
	}

	order, tickets, err := s.repo.Pay(ctx, orderID, userID, proofPath)
	if err != nil {
		removeFile(proofPath)
		return nil, nil, err
	}
	return order, tickets, nil
}
