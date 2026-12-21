package subscription

import (
	"context"
	"errors"

	accesspb "libkey/internal/pb/access"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	accesspb.UnimplementedSubscriptionServiceServer
	svc *Service
}

func NewServer(svc *Service) *Server {
	return &Server{svc: svc}
}

func mapError(err error) error {
	if errors.Is(err, ErrInvalidInput) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, err.Error())
}

func (s *Server) CheckAccess(ctx context.Context, req *accesspb.CheckAccessRequest) (*accesspb.CheckAccessResponse, error) {
	res, err := s.svc.CheckAccess(ctx, req.GetUserId(), req.GetCategoryId())
	if err != nil {
		return nil, mapError(err)
	}
	return &accesspb.CheckAccessResponse{
		Allowed:       res.Allowed,
		ExpiresAtUnix: res.ExpiresAtUnix,
		Reason:        res.Reason,
	}, nil
}

func (s *Server) CreateSubscription(ctx context.Context, req *accesspb.CreateSubscriptionRequest) (*accesspb.CreateSubscriptionResponse, error) {
	exp, err := s.svc.CreateSubscription(ctx, req.GetUserId(), req.GetCategoryId(), int(req.GetDays()))
	if err != nil {
		return nil, mapError(err)
	}
	return &accesspb.CreateSubscriptionResponse{ExpiresAtUnix: exp.Unix()}, nil
}

func (s *Server) GetStats(ctx context.Context, _ *accesspb.GetStatsRequest) (*accesspb.GetStatsResponse, error) {
	counts, err := s.svc.GetStats(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]*accesspb.CategoryCount, 0, len(counts))
	for _, c := range counts {
		out = append(out, &accesspb.CategoryCount{
			CategoryId: c.CategoryID,
			Reads:      c.Reads,
		})
	}
	return &accesspb.GetStatsResponse{Categories: out}, nil
}
