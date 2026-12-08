package invoices

import "context"

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetForUser(ctx context.Context, sessionID, userID int64) (*Invoice, error) {
	return s.repo.GetBySessionAndUser(ctx, sessionID, userID)
}
