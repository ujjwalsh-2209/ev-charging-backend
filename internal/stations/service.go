package stations

import "context"

const (
	defaultRadiusKm = 10.0
	maxRadiusKm     = 100.0
	defaultLimit    = 20
	maxLimit        = 50
)

type StationStore interface {
	Search(ctx context.Context, p SearchParams, box BoundingBox) ([]Summary, error)
	GetByID(ctx context.Context, id int64) (*Station, error)
}

type Service struct {
	repo StationStore
}

func NewService(repo StationStore) *Service {
	return &Service{repo: repo}
}

func (s *Service) Search(ctx context.Context, p SearchParams) ([]Summary, error) {
	if p.RadiusKm <= 0 {
		p.RadiusKm = defaultRadiusKm
	} else if p.RadiusKm > maxRadiusKm {
		p.RadiusKm = maxRadiusKm
	}

	if p.Limit <= 0 {
		p.Limit = defaultLimit
	} else if p.Limit > maxLimit {
		p.Limit = maxLimit
	}

	return s.repo.Search(ctx, p, NewBoundingBox(p.Lat, p.Lng, p.RadiusKm))
}

func (s *Service) Get(ctx context.Context, id int64) (*Station, error) {
	return s.repo.GetByID(ctx, id)
}
