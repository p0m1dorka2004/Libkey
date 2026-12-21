package subscription

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Repository interface {
	Create(ctx context.Context, sub Subscription) error
	GetLatest(ctx context.Context, userID, categoryID string) (*Subscription, error)
	AddRead(ctx context.Context, eventID, categoryID string) (bool, error)
	Stats(ctx context.Context) ([]CategoryCount, error)
}

type Service struct {
	repo  Repository
	cache Cache
	log   *slog.Logger
}

func NewService(repo Repository, cache Cache, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, cache: cache, log: log}
}

func canonUser(userID string) string {
	return strings.ToLower(strings.TrimSpace(userID))
}

func (s *Service) CreateSubscription(ctx context.Context, userID, categoryID string, days int) (time.Time, error) {
	uid := canonUser(userID)
	cid := strings.TrimSpace(categoryID)
	if uid == "" || cid == "" || days < 1 || days > 365 {
		return time.Time{}, ErrInvalidInput
	}

	now := time.Now().UTC()
	expiresAt := now.Add(time.Duration(days) * 24 * time.Hour)
	sub := Subscription{
		ID:         uuid.NewString(),
		UserID:     uid,
		CategoryID: cid,
		StartsAt:   now,
		ExpiresAt:  expiresAt,
		Status:     "active",
	}
	if err := s.repo.Create(ctx, sub); err != nil {
		return time.Time{}, err
	}

	s.cache.Set(ctx, uid, cid, AccessResult{
		Allowed:       true,
		ExpiresAtUnix: expiresAt.Unix(),
		Reason:        "active",
	})
	return expiresAt, nil
}

func (s *Service) CheckAccess(ctx context.Context, userID, categoryID string) (AccessResult, error) {
	uid := canonUser(userID)
	cid := strings.TrimSpace(categoryID)
	if uid == "" || cid == "" {
		return AccessResult{}, ErrInvalidInput
	}

	if res, ok := s.cache.Get(ctx, uid, cid); ok {
		s.log.Info("cache hit", "user", uid, "category", cid, "allowed", res.Allowed)
		return res, nil
	}
	s.log.Info("cache miss", "user", uid, "category", cid)

	sub, err := s.repo.GetLatest(ctx, uid, cid)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return AccessResult{Allowed: false, Reason: "not_found"}, nil
		}
		return AccessResult{}, err
	}
	if sub.Status != "active" {
		return AccessResult{Allowed: false, Reason: "not_found"}, nil
	}
	if !sub.ExpiresAt.After(time.Now()) {
		return AccessResult{Allowed: false, ExpiresAtUnix: sub.ExpiresAt.Unix(), Reason: "expired"}, nil
	}

	res := AccessResult{
		Allowed:       true,
		ExpiresAtUnix: sub.ExpiresAt.Unix(),
		Reason:        "active",
	}
	s.cache.Set(ctx, uid, cid, res)
	return res, nil
}

func (s *Service) HandleBookRead(ctx context.Context, eventID, categoryID string) error {
	_, err := s.repo.AddRead(ctx, eventID, categoryID)
	return err
}

func (s *Service) GetStats(ctx context.Context) ([]CategoryCount, error) {
	return s.repo.Stats(ctx)
}
