package library

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeRepo struct {
	book *Book
	err  error
}

func (f *fakeRepo) GetBook(_ context.Context, _ int64) (*Book, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.book, nil
}

type fakeSub struct {
	allowed    bool
	reason     string
	err        error
	expiresAt  time.Time
	createErr  error
	stats      []CategoryCount
	statsErr   error
	lastUser   string
	lastCat    string
	lastDays   int
	checkCalls int
}

func (f *fakeSub) CheckAccess(_ context.Context, userID, categoryID string) (bool, string, error) {
	f.checkCalls++
	f.lastUser = userID
	f.lastCat = categoryID
	return f.allowed, f.reason, f.err
}

func (f *fakeSub) CreateSubscription(_ context.Context, userID, categoryID string, days int) (time.Time, error) {
	f.lastUser = userID
	f.lastCat = categoryID
	f.lastDays = days
	return f.expiresAt, f.createErr
}

func (f *fakeSub) GetStats(_ context.Context) ([]CategoryCount, error) {
	return f.stats, f.statsErr
}

type fakePub struct {
	calls int
	event BookReadEvent
}

func (f *fakePub) PublishBookRead(event BookReadEvent) {
	f.calls++
	f.event = event
}

func newTestService(repo Repository, sub SubscriptionClient, pub EventPublisher) *Service {
	return NewService(repo, sub, pub, nil)
}

func TestGetBook(t *testing.T) {
	ctx := context.Background()
	book := &Book{ID: 1, Title: "Война и мир", CategoryID: "classic"}

	t.Run("invalid id", func(t *testing.T) {
		svc := newTestService(&fakeRepo{book: book}, &fakeSub{}, &fakePub{})
		if _, err := svc.GetBook(ctx, 0); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("want ErrInvalidInput, got %v", err)
		}
	})

	t.Run("success", func(t *testing.T) {
		svc := newTestService(&fakeRepo{book: book}, &fakeSub{}, &fakePub{})
		got, err := svc.GetBook(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		if got.Title != "Война и мир" {
			t.Fatalf("unexpected book: %+v", got)
		}
	})

	t.Run("not found", func(t *testing.T) {
		svc := newTestService(&fakeRepo{err: ErrNotFound}, &fakeSub{}, &fakePub{})
		if _, err := svc.GetBook(ctx, 99); !errors.Is(err, ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})
}

func TestReadBook(t *testing.T) {
	ctx := context.Background()
	book := &Book{ID: 1, Title: "Война и мир", CategoryID: "classic"}

	t.Run("empty user", func(t *testing.T) {
		svc := newTestService(&fakeRepo{book: book}, &fakeSub{allowed: true}, &fakePub{})
		if _, err := svc.ReadBook(ctx, "   ", 1); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("want ErrInvalidInput, got %v", err)
		}
	})

	t.Run("book not found", func(t *testing.T) {
		svc := newTestService(&fakeRepo{err: ErrNotFound}, &fakeSub{}, &fakePub{})
		if _, err := svc.ReadBook(ctx, "42", 1); !errors.Is(err, ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})

	t.Run("access denied", func(t *testing.T) {
		pub := &fakePub{}
		svc := newTestService(&fakeRepo{book: book}, &fakeSub{allowed: false, reason: "not_found"}, pub)
		if _, err := svc.ReadBook(ctx, "42", 1); !errors.Is(err, ErrAccessDenied) {
			t.Fatalf("want ErrAccessDenied, got %v", err)
		}
		if pub.calls != 0 {
			t.Fatalf("event must not be published, calls=%d", pub.calls)
		}
	})

	t.Run("subscription unavailable", func(t *testing.T) {
		pub := &fakePub{}
		svc := newTestService(&fakeRepo{book: book}, &fakeSub{err: errors.New("grpc down")}, pub)
		if _, err := svc.ReadBook(ctx, "42", 1); !errors.Is(err, ErrAccessUnavailable) {
			t.Fatalf("want ErrAccessUnavailable, got %v", err)
		}
		if pub.calls != 0 {
			t.Fatalf("event must not be published")
		}
	})

	t.Run("success", func(t *testing.T) {
		sub := &fakeSub{allowed: true, reason: "active"}
		pub := &fakePub{}
		svc := newTestService(&fakeRepo{book: book}, sub, pub)

		got, err := svc.ReadBook(ctx, "  User-42 ", 1)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != 1 {
			t.Fatalf("unexpected book: %+v", got)
		}
		if sub.lastUser != "user-42" || sub.lastCat != "classic" {
			t.Fatalf("unexpected check args: %q %q", sub.lastUser, sub.lastCat)
		}
		if pub.calls != 1 {
			t.Fatalf("want 1 published event, got %d", pub.calls)
		}
		ev := pub.event
		if ev.EventID == "" || ev.UserID != "user-42" || ev.BookID != 1 || ev.CategoryID != "classic" || ev.ReadAt.IsZero() {
			t.Fatalf("unexpected event: %+v", ev)
		}
	})
}

func TestCreateSubscription(t *testing.T) {
	ctx := context.Background()

	invalid := []struct {
		name               string
		userID, categoryID string
		days               int
	}{
		{"empty user", "", "classic", 30},
		{"empty category", "42", "  ", 30},
		{"days too small", "42", "classic", 0},
		{"days too big", "42", "classic", 366},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			sub := &fakeSub{}
			svc := newTestService(&fakeRepo{}, sub, &fakePub{})
			if _, err := svc.CreateSubscription(ctx, tc.userID, tc.categoryID, tc.days); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("want ErrInvalidInput, got %v", err)
			}
			if sub.lastUser != "" {
				t.Fatalf("subscription client must not be called")
			}
		})
	}

	t.Run("success", func(t *testing.T) {
		exp := time.Now().Add(24 * time.Hour)
		sub := &fakeSub{expiresAt: exp}
		svc := newTestService(&fakeRepo{}, sub, &fakePub{})
		got, err := svc.CreateSubscription(ctx, " 42 ", " classic ", 30)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Equal(exp) {
			t.Fatalf("want %v, got %v", exp, got)
		}
		if sub.lastUser != "42" || sub.lastCat != "classic" || sub.lastDays != 30 {
			t.Fatalf("unexpected args: %q %q %d", sub.lastUser, sub.lastCat, sub.lastDays)
		}
	})

	t.Run("client error", func(t *testing.T) {
		wantErr := errors.New("boom")
		svc := newTestService(&fakeRepo{}, &fakeSub{createErr: wantErr}, &fakePub{})
		if _, err := svc.CreateSubscription(ctx, "42", "classic", 30); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}

func TestStats(t *testing.T) {
	ctx := context.Background()
	counts := []CategoryCount{{CategoryID: "classic", Reads: 2}}

	t.Run("success", func(t *testing.T) {
		svc := newTestService(&fakeRepo{}, &fakeSub{stats: counts}, &fakePub{})
		got, err := svc.Stats(ctx)
		if err != nil || len(got) != 1 || got[0].Reads != 2 {
			t.Fatalf("unexpected stats: %+v, err=%v", got, err)
		}
	})

	t.Run("error", func(t *testing.T) {
		wantErr := errors.New("stats down")
		svc := newTestService(&fakeRepo{}, &fakeSub{statsErr: wantErr}, &fakePub{})
		if _, err := svc.Stats(ctx); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}
