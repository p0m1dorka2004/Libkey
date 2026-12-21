package subscription

import (
	"context"
	"errors"
	"testing"
	"time"

	accesspb "libkey/internal/pb/access"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestServerCheckAccess(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		expires := time.Now().Add(time.Hour)
		repo := &fakeRepo{sub: &Subscription{Status: "active", ExpiresAt: expires}}
		srv := NewServer(newTestService(repo, &fakeCache{}))

		resp, err := srv.CheckAccess(ctx, &accesspb.CheckAccessRequest{UserId: "42", CategoryId: "classic"})
		if err != nil {
			t.Fatal(err)
		}
		if !resp.GetAllowed() || resp.GetReason() != "active" || resp.GetExpiresAtUnix() != expires.Unix() {
			t.Fatalf("unexpected response: %+v", resp)
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		srv := NewServer(newTestService(&fakeRepo{}, &fakeCache{}))
		_, err := srv.CheckAccess(ctx, &accesspb.CheckAccessRequest{UserId: "", CategoryId: "classic"})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("want InvalidArgument, got %v", err)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		repo := &fakeRepo{getErr: errors.New("db down")}
		srv := NewServer(newTestService(repo, &fakeCache{}))
		_, err := srv.CheckAccess(ctx, &accesspb.CheckAccessRequest{UserId: "42", CategoryId: "classic"})
		if status.Code(err) != codes.Internal {
			t.Fatalf("want Internal, got %v", err)
		}
	})
}

func TestServerCreateSubscription(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		srv := NewServer(newTestService(&fakeRepo{}, &fakeCache{}))
		resp, err := srv.CreateSubscription(ctx, &accesspb.CreateSubscriptionRequest{
			UserId: "42", CategoryId: "classic", Days: 30,
		})
		if err != nil {
			t.Fatal(err)
		}
		want := time.Now().Add(30 * 24 * time.Hour).Unix()
		if resp.GetExpiresAtUnix() < want-60 || resp.GetExpiresAtUnix() > want+60 {
			t.Fatalf("unexpected expires_at_unix: %d", resp.GetExpiresAtUnix())
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		srv := NewServer(newTestService(&fakeRepo{}, &fakeCache{}))
		_, err := srv.CreateSubscription(ctx, &accesspb.CreateSubscriptionRequest{
			UserId: "42", CategoryId: "classic", Days: 0,
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("want InvalidArgument, got %v", err)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		repo := &fakeRepo{createErr: errors.New("insert failed")}
		srv := NewServer(newTestService(repo, &fakeCache{}))
		_, err := srv.CreateSubscription(ctx, &accesspb.CreateSubscriptionRequest{
			UserId: "42", CategoryId: "classic", Days: 30,
		})
		if status.Code(err) != codes.Internal {
			t.Fatalf("want Internal, got %v", err)
		}
	})
}

func TestServerGetStats(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		repo := &fakeRepo{stats: []CategoryCount{{CategoryID: "classic", Reads: 3}}}
		srv := NewServer(newTestService(repo, &fakeCache{}))
		resp, err := srv.GetStats(ctx, &accesspb.GetStatsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.GetCategories()) != 1 || resp.GetCategories()[0].GetCategoryId() != "classic" || resp.GetCategories()[0].GetReads() != 3 {
			t.Fatalf("unexpected response: %+v", resp)
		}
	})

	t.Run("error", func(t *testing.T) {
		repo := &fakeRepo{statsErr: errors.New("db down")}
		srv := NewServer(newTestService(repo, &fakeCache{}))
		_, err := srv.GetStats(ctx, &accesspb.GetStatsRequest{})
		if status.Code(err) != codes.Internal {
			t.Fatalf("want Internal, got %v", err)
		}
	})
}
