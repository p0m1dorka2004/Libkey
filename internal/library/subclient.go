package library

import (
	"context"
	"time"

	accesspb "libkey/internal/pb/access"

	"google.golang.org/grpc"
)

type CategoryCount struct {
	CategoryID string
	Reads      int64
}

type SubscriptionClient interface {
	CheckAccess(ctx context.Context, userID, categoryID string) (allowed bool, reason string, err error)
	CreateSubscription(ctx context.Context, userID, categoryID string, days int) (time.Time, error)
	GetStats(ctx context.Context) ([]CategoryCount, error)
}

type GRPCSubscriptionClient struct {
	client accesspb.SubscriptionServiceClient
}

func NewGRPCSubscriptionClient(conn *grpc.ClientConn) *GRPCSubscriptionClient {
	return &GRPCSubscriptionClient{client: accesspb.NewSubscriptionServiceClient(conn)}
}

func (c *GRPCSubscriptionClient) CheckAccess(ctx context.Context, userID, categoryID string) (bool, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	resp, err := c.client.CheckAccess(ctx, &accesspb.CheckAccessRequest{
		UserId:     userID,
		CategoryId: categoryID,
	})
	if err != nil {
		return false, "", err
	}
	return resp.GetAllowed(), resp.GetReason(), nil
}

func (c *GRPCSubscriptionClient) CreateSubscription(ctx context.Context, userID, categoryID string, days int) (time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	resp, err := c.client.CreateSubscription(ctx, &accesspb.CreateSubscriptionRequest{
		UserId:     userID,
		CategoryId: categoryID,
		Days:       int32(days),
	})
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(resp.GetExpiresAtUnix(), 0), nil
}

func (c *GRPCSubscriptionClient) GetStats(ctx context.Context) ([]CategoryCount, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	resp, err := c.client.GetStats(ctx, &accesspb.GetStatsRequest{})
	if err != nil {
		return nil, err
	}

	out := make([]CategoryCount, 0, len(resp.GetCategories()))
	for _, cat := range resp.GetCategories() {
		out = append(out, CategoryCount{CategoryID: cat.GetCategoryId(), Reads: cat.GetReads()})
	}
	return out, nil
}
