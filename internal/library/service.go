package library

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Repository interface {
	GetBook(ctx context.Context, id int64) (*Book, error)
}

type Service struct {
	repo Repository
	sub  SubscriptionClient
	pub  EventPublisher
	log  *slog.Logger
}

func NewService(repo Repository, sub SubscriptionClient, pub EventPublisher, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, sub: sub, pub: pub, log: log}
}

func canonUser(userID string) string {
	return strings.ToLower(strings.TrimSpace(userID))
}

func (s *Service) GetBook(ctx context.Context, id int64) (*Book, error) {
	if id <= 0 {
		return nil, ErrInvalidInput
	}
	return s.repo.GetBook(ctx, id)
}

func (s *Service) ReadBook(ctx context.Context, userID string, bookID int64) (*Book, error) {
	uid := canonUser(userID)
	if uid == "" {
		return nil, ErrInvalidInput
	}

	book, err := s.repo.GetBook(ctx, bookID)
	if err != nil {
		return nil, err
	}

	allowed, _, err := s.sub.CheckAccess(ctx, uid, book.CategoryID)
	if err != nil {
		return nil, ErrAccessUnavailable
	}
	if !allowed {
		return nil, ErrAccessDenied
	}

	s.pub.PublishBookRead(BookReadEvent{
		EventID:    uuid.NewString(),
		UserID:     uid,
		BookID:     book.ID,
		CategoryID: book.CategoryID,
		ReadAt:     time.Now().UTC(),
	})
	return book, nil
}

func (s *Service) CreateSubscription(ctx context.Context, userID, categoryID string, days int) (time.Time, error) {
	uid := canonUser(userID)
	cid := strings.TrimSpace(categoryID)
	if uid == "" || cid == "" || days < 1 || days > 365 {
		return time.Time{}, ErrInvalidInput
	}
	return s.sub.CreateSubscription(ctx, uid, cid, days)
}

func (s *Service) Stats(ctx context.Context) ([]CategoryCount, error) {
	return s.sub.GetStats(ctx)
}
