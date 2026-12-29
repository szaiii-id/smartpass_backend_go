package service

import (
	"context"

	"smartpass_api/internal/models"
	"smartpass_api/internal/repository"
)

type TicketService interface {
	List(ctx context.Context, userID uint64) ([]models.Ticket, error)
	Validate(ctx context.Context, ticketCode string) (*models.Ticket, error)
}

type ticketService struct {
	repo repository.TicketRepository
}

func NewTicketService(repo repository.TicketRepository) TicketService {
	return &ticketService{repo: repo}
}

func (s *ticketService) List(ctx context.Context, userID uint64) ([]models.Ticket, error) {
	return s.repo.ListByUser(ctx, userID)
}

func (s *ticketService) Validate(ctx context.Context, ticketCode string) (*models.Ticket, error) {
	return s.repo.Validate(ctx, ticketCode)
}
