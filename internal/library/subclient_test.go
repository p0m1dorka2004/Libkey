package library

import (
	"context"
	"errors"
	"testing"
	"time"

	accesspb "libkey/internal/pb/access"

	"google.golang.org/grpc"
)

type fakeAccessClient struct {
	checkResp  *accesspb.CheckAccessResponse
	checkErr   error
	createResp *accesspb.CreateSubscriptionResponse
	createErr  error
	statsResp  *accesspb.GetStatsResponse
	statsErr   error
	lastCheck  *accesspb.CheckAccessRequest
	lastCreate *accesspb.CreateSubscriptionRequest
}

func (f *fakeAccessClient) CheckAccess(_ context.Context, in *accesspb.CheckAccessRequest, _ ...grpc.CallOption) (*accesspb.CheckAccessResponse, error) {
	f.lastCheck = in
	return f.checkResp, f.checkErr
}

func (f *fakeAccessClient) CreateSubscription(_ context.Context, in *accesspb.CreateSubscriptionRequest, _ ...grpc.CallOption) (*accesspb.CreateSubscriptionResponse, error) {
	f.lastCreate = in
	return f.createResp, f.createErr
}

func (f *fakeAccessClient) GetStats(_ context.Context, _ *accesspb.GetStatsRequest, _ ...grpc.CallOption) (*accesspb.GetStatsResponse, error) {
	return f.statsResp, f.statsErr
}

func TestNewGRPCSubscriptionClient(t *testing.T) {
	if c := NewGRPCSubscriptionClient(nil); c == nil {
		t.Fatal("client is nil")
	}
}

func TestGRPCSubscriptionClientCheckAccess(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		fake := &fakeAccessClient{checkResp: &accesspb.CheckAccessResponse{
			Allowed:       true,
			ExpiresAtUnix: 123,
			Reason:        "active",
		}}
		c := &GRPCSubscriptionClient{client: fake}
		allowed, reason, err := c.CheckAccess(ctx, "42", "classic")
		if err != nil {
			t.Fatal(err)
		}
		if !allowed || reason != "active" {
			t.Fatalf("unexpected result: allowed=%v reason=%q", allowed, reason)
		}
		if fake.lastCheck == nil || fake.lastCheck.GetUserId() != "42" || fake.lastCheck.GetCategoryId() != "classic" {
			t.Fatalf("unexpected request: %+v", fake.lastCheck)
		}
	})

	t.Run("error", func(t *testing.T) {
		wantErr := errors.New("rpc failed")
		fake := &fakeAccessClient{checkErr: wantErr}
		c := &GRPCSubscriptionClient{client: fake}
		allowed, reason, err := c.CheckAccess(ctx, "42", "classic")
		if !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
		if allowed || reason != "" {
			t.Fatalf("unexpected result: allowed=%v reason=%q", allowed, reason)
		}
	})
}

func TestGRPCSubscriptionClientCreateSubscription(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		fake := &fakeAccessClient{createResp: &accesspb.CreateSubscriptionResponse{ExpiresAtUnix: 1700000000}}
		c := &GRPCSubscriptionClient{client: fake}
		exp, err := c.CreateSubscription(ctx, "42", "classic", 30)
		if err != nil {
			t.Fatal(err)
		}
		if !exp.Equal(time.Unix(1700000000, 0)) {
			t.Fatalf("unexpected expires_at: %v", exp)
		}
		if fake.lastCreate == nil || fake.lastCreate.GetUserId() != "42" ||
			fake.lastCreate.GetCategoryId() != "classic" || fake.lastCreate.GetDays() != 30 {
			t.Fatalf("unexpected request: %+v", fake.lastCreate)
		}
	})

	t.Run("error", func(t *testing.T) {
		wantErr := errors.New("rpc failed")
		fake := &fakeAccessClient{createErr: wantErr}
		c := &GRPCSubscriptionClient{client: fake}
		if _, err := c.CreateSubscription(ctx, "42", "classic", 30); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}

func TestGRPCSubscriptionClientGetStats(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		fake := &fakeAccessClient{statsResp: &accesspb.GetStatsResponse{Categories: []*accesspb.CategoryCount{
			{CategoryId: "classic", Reads: 5},
			{CategoryId: "math", Reads: 1},
		}}}
		c := &GRPCSubscriptionClient{client: fake}
		got, err := c.GetStats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].CategoryID != "classic" || got[0].Reads != 5 || got[1].CategoryID != "math" || got[1].Reads != 1 {
			t.Fatalf("unexpected stats: %+v", got)
		}
	})

	t.Run("empty", func(t *testing.T) {
		fake := &fakeAccessClient{statsResp: &accesspb.GetStatsResponse{}}
		c := &GRPCSubscriptionClient{client: fake}
		got, err := c.GetStats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Fatalf("want empty stats, got %+v", got)
		}
	})

	t.Run("error", func(t *testing.T) {
		wantErr := errors.New("rpc failed")
		fake := &fakeAccessClient{statsErr: wantErr}
		c := &GRPCSubscriptionClient{client: fake}
		if _, err := c.GetStats(ctx); !errors.Is(err, wantErr) {
			t.Fatalf("want %v, got %v", wantErr, err)
		}
	})
}
