package subscription

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeRepo struct {
	sub        *Subscription
	getErr     error
	createErr  error
	created    *Subscription
	addReadErr error
	stats      []CategoryCount
	statsErr   error
	readEvent  string
	readCat    string
}

func (f *fakeRepo) Create(_ context.Context, sub Subscription) error {
	f.created = &sub
	return f.createErr
}

func (f *fakeRepo) GetLatest(_ context.Context, _, _ string) (*Subscription, error) {
	return f.sub, f.getErr
}

func (f *fakeRepo) AddRead(_ context.Context, eventID, categoryID string) (bool, error) {
	f.readEvent = eventID
	f.readCat = categoryID
	return true, f.addReadErr
}

func (f *fakeRepo) Stats(_ context.Context) ([]CategoryCount, error) {
	return f.stats, f.statsErr
}

type fakeCache struct {
	res       AccessResult
	ok        bool
	setCalled bool
	setUser   string
	setCat    string
	setRes    AccessResult
}

func (f *fakeCache) Get(_ context.Context, _, _ string) (AccessResult, bool) {
	return f.res, f.ok
}

func (f *fakeCache) Set(_ context.Context, userID, categoryID string, res AccessResult) {
	f.setCalled = true
	f.setUser = userID
	f.setCat = categoryID
	f.setRes = res
}

func newTestService(repo Repository, cache Cache) *Service {
	return NewService(repo, cache, nil)
}

func TestCreateSubscriptionService(t *testing.T) {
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
			repo := &fakeRepo{}
			cache := &fakeCache{}
			svc := newTestService(repo, cache)
			if _, err := svc.CreateSubscription(ctx, tc.userID, tc.categoryID, tc.days); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("want ErrInvalidInput, got %v", err)
			}
			if repo.created != nil || cache.setCalled {
				t.Fatal("dependencies must not be called on invalid input")
			}
		})
	}

	t.Run("repo error", func(t *testing.T) {
		wantErr := errors.New("insert failed")
		cache := &fakeCache{}
		svc := newTestService(&fakeRepo{createErr: wantErr}, cache)
		if _, err := svc.CreateSubscription(ctx, "42", "classic", 30); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
		if cache.setCalled {
			t.Fatal("cache must not be warmed on failed insert")
		}
	})

	t.Run("success", func(t *testing.T) {
		repo := &fakeRepo{}
		cache := &fakeCache{}
		svc := newTestService(repo, cache)

		before := time.Now()
		exp, err := svc.CreateSubscription(ctx, " 42 ", " classic ", 30)
		if err != nil {
			t.Fatal(err)
		}
		if exp.Before(before.Add(30*24*time.Hour-time.Minute)) || exp.After(time.Now().Add(30*24*time.Hour+time.Minute)) {
			t.Fatalf("unexpected expires_at: %v", exp)
		}
		if repo.created == nil {
			t.Fatal("subscription was not saved")
		}
		if repo.created.ID == "" || repo.created.UserID != "42" || repo.created.CategoryID != "classic" ||
			repo.created.Status != "active" || !repo.created.ExpiresAt.Equal(exp) {
			t.Fatalf("unexpected subscription: %+v", repo.created)
		}
		if !cache.setCalled || cache.setUser != "42" || cache.setCat != "classic" {
			t.Fatalf("cache was not warmed: %+v", cache)
		}
		if !cache.setRes.Allowed || cache.setRes.Reason != "active" || cache.setRes.ExpiresAtUnix != exp.Unix() {
			t.Fatalf("unexpected cached result: %+v", cache.setRes)
		}
	})
}

func TestCheckAccessService(t *testing.T) {
	ctx := context.Background()

	t.Run("invalid input", func(t *testing.T) {
		svc := newTestService(&fakeRepo{}, &fakeCache{})
		if _, err := svc.CheckAccess(ctx, "", "classic"); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("want ErrInvalidInput, got %v", err)
		}
		if _, err := svc.CheckAccess(ctx, "42", "  "); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("want ErrInvalidInput, got %v", err)
		}
	})

	t.Run("cache hit", func(t *testing.T) {
		cached := AccessResult{Allowed: true, ExpiresAtUnix: 123, Reason: "active"}
		repo := &fakeRepo{getErr: errors.New("repo must not be called")}
		cache := &fakeCache{ok: true, res: cached}
		svc := newTestService(repo, cache)
		got, err := svc.CheckAccess(ctx, "42", "classic")
		if err != nil {
			t.Fatal(err)
		}
		if got != cached {
			t.Fatalf("want %+v, got %+v", cached, got)
		}
	})

	t.Run("cache miss and not found", func(t *testing.T) {
		cache := &fakeCache{}
		svc := newTestService(&fakeRepo{getErr: ErrNotFound}, cache)
		got, err := svc.CheckAccess(ctx, "42", "classic")
		if err != nil {
			t.Fatal(err)
		}
		if got.Allowed || got.Reason != "not_found" {
			t.Fatalf("unexpected result: %+v", got)
		}
		if cache.setCalled {
			t.Fatal("not_found result must not be cached")
		}
	})

	t.Run("repo error", func(t *testing.T) {
		wantErr := errors.New("db down")
		svc := newTestService(&fakeRepo{getErr: wantErr}, &fakeCache{})
		if _, err := svc.CheckAccess(ctx, "42", "classic"); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})

	t.Run("inactive status", func(t *testing.T) {
		repo := &fakeRepo{sub: &Subscription{Status: "cancelled", ExpiresAt: time.Now().Add(time.Hour)}}
		svc := newTestService(repo, &fakeCache{})
		got, err := svc.CheckAccess(ctx, "42", "classic")
		if err != nil {
			t.Fatal(err)
		}
		if got.Allowed || got.Reason != "not_found" {
			t.Fatalf("unexpected result: %+v", got)
		}
	})

	t.Run("expired subscription", func(t *testing.T) {
		expires := time.Now().Add(-time.Hour)
		repo := &fakeRepo{sub: &Subscription{Status: "active", ExpiresAt: expires}}
		cache := &fakeCache{}
		svc := newTestService(repo, cache)
		got, err := svc.CheckAccess(ctx, "42", "classic")
		if err != nil {
			t.Fatal(err)
		}
		if got.Allowed || got.Reason != "expired" || got.ExpiresAtUnix != expires.Unix() {
			t.Fatalf("unexpected result: %+v", got)
		}
		if cache.setCalled {
			t.Fatal("expired result must not be cached")
		}
	})

	t.Run("active subscription", func(t *testing.T) {
		expires := time.Now().Add(time.Hour)
		repo := &fakeRepo{sub: &Subscription{Status: "active", ExpiresAt: expires}}
		cache := &fakeCache{}
		svc := newTestService(repo, cache)
		got, err := svc.CheckAccess(ctx, " 42 ", "classic")
		if err != nil {
			t.Fatal(err)
		}
		if !got.Allowed || got.Reason != "active" || got.ExpiresAtUnix != expires.Unix() {
			t.Fatalf("unexpected result: %+v", got)
		}
		if !cache.setCalled || cache.setRes != got {
			t.Fatalf("cache was not filled: %+v", cache)
		}
	})
}

func TestHandleBookReadService(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		repo := &fakeRepo{}
		svc := newTestService(repo, &fakeCache{})
		if err := svc.HandleBookRead(ctx, "evt-1", "classic"); err != nil {
			t.Fatal(err)
		}
		if repo.readEvent != "evt-1" || repo.readCat != "classic" {
			t.Fatalf("unexpected args: %q %q", repo.readEvent, repo.readCat)
		}
	})

	t.Run("error", func(t *testing.T) {
		wantErr := errors.New("db down")
		svc := newTestService(&fakeRepo{addReadErr: wantErr}, &fakeCache{})
		if err := svc.HandleBookRead(ctx, "evt-1", "classic"); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}

func TestGetStatsService(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		counts := []CategoryCount{{CategoryID: "classic", Reads: 2}}
		svc := newTestService(&fakeRepo{stats: counts}, &fakeCache{})
		got, err := svc.GetStats(ctx)
		if err != nil || len(got) != 1 || got[0].Reads != 2 {
			t.Fatalf("unexpected stats: %+v, err=%v", got, err)
		}
	})

	t.Run("error", func(t *testing.T) {
		wantErr := errors.New("stats down")
		svc := newTestService(&fakeRepo{statsErr: wantErr}, &fakeCache{})
		if _, err := svc.GetStats(ctx); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}
