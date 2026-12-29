package service

import (
	"context"

	"smartpass_api/internal/models"
	"smartpass_api/internal/repository"
)

type EventService interface {
	List(ctx context.Context, search string) ([]models.Event, error)
}

type eventService struct {
	repo repository.EventRepository
}

func NewEventService(repo repository.EventRepository) EventService {
	return &eventService{repo: repo}
}

func (s *eventService) List(ctx context.Context, search string) ([]models.Event, error) {
	return s.repo.List(ctx, search)
}
