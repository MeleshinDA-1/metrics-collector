package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/MeleshinDA-1/metrics-collector/internal/network"
	metricspb "github.com/MeleshinDA-1/metrics-collector/internal/proto"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func startGRPC(group *errgroup.Group, ctx context.Context, address string, subnet netip.Prefix, service metricspb.MetricsServer) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen for gRPC: %w", err)
	}
	server := grpc.NewServer(grpc.UnaryInterceptor(checkTrustedSubnet(subnet)))
	metricspb.RegisterMetricsServer(server, service)
	group.Go(func() error {
		if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return fmt.Errorf("run gRPC server: %w", err)
		}
		return nil
	})
	group.Go(func() error {
		<-ctx.Done()
		deadline := time.AfterFunc(requestDrainTimeout, server.Stop)
		defer deadline.Stop()
		server.GracefulStop()
		return nil
	})
	return nil
}

func checkTrustedSubnet(subnet netip.Prefix) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if !network.AllowsIP(subnet, metadata.ValueFromIncomingContext(ctx, network.RealIPHeader)) {
			return nil, status.Error(codes.PermissionDenied, "agent IP is outside the trusted subnet")
		}
		return handler(ctx, request)
	}
}
