package server

import (
	"context"
	"time"

	"github.com/pplmx/caelum/internal/health"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

const (
	grpcHealthTimeout = 2 * time.Second
	grpcHealthPoll    = time.Second
)

type grpcHealthServer struct {
	grpc_health_v1.UnimplementedHealthServer
	checker  health.Checker
	services map[string]struct{}
}

func newGRPCHealthServer(checker health.Checker) *grpcHealthServer {
	return &grpcHealthServer{
		checker: checker,
		services: map[string]struct{}{
			"":                          {},
			"caelum.v1.CategoryService": {},
			"caelum.v1.CommentService":  {},
			"caelum.v1.PostService":     {},
			"caelum.v1.TagService":      {},
		},
	}
}

func (s *grpcHealthServer) Check(
	ctx context.Context,
	req *grpc_health_v1.HealthCheckRequest,
) (*grpc_health_v1.HealthCheckResponse, error) {
	if _, ok := s.services[req.GetService()]; !ok {
		return nil, status.Error(codes.NotFound, "unknown service")
	}
	return &grpc_health_v1.HealthCheckResponse{Status: s.currentStatus(ctx)}, nil
}

func (s *grpcHealthServer) Watch(
	req *grpc_health_v1.HealthCheckRequest,
	stream grpc_health_v1.Health_WatchServer,
) error {
	if _, ok := s.services[req.GetService()]; !ok {
		return status.Error(codes.NotFound, "unknown service")
	}
	var last grpc_health_v1.HealthCheckResponse_ServingStatus
	evaluate := func() grpc_health_v1.HealthCheckResponse_ServingStatus {
		return s.currentStatus(stream.Context())
	}
	current := evaluate()
	if current != last {
		if err := stream.Send(&grpc_health_v1.HealthCheckResponse{Status: current}); err != nil {
			return err
		}
		last = current
	}

	ticker := time.NewTicker(grpcHealthPoll)
	defer ticker.Stop()
	for {
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case <-ticker.C:
			current = evaluate()
			if current == last {
				continue
			}
			if err := stream.Send(&grpc_health_v1.HealthCheckResponse{Status: current}); err != nil {
				return err
			}
			last = current
		}
	}
}

func (s *grpcHealthServer) currentStatus(ctx context.Context) grpc_health_v1.HealthCheckResponse_ServingStatus {
	if s.checker == nil {
		return grpc_health_v1.HealthCheckResponse_NOT_SERVING
	}
	checkCtx, cancel := context.WithTimeout(ctx, grpcHealthTimeout)
	defer cancel()
	if err := s.checker.Check(checkCtx); err != nil {
		return grpc_health_v1.HealthCheckResponse_NOT_SERVING
	}
	return grpc_health_v1.HealthCheckResponse_SERVING
}
