package agent

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	metricspb "github.com/MeleshinDA-1/metrics-collector/internal/proto"
	"github.com/MeleshinDA-1/metrics-collector/internal/retry"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type retryMetricsServer struct {
	metricspb.UnimplementedMetricsServer
	handle func(context.Context, *metricspb.UpdateMetricsRequest) (*metricspb.UpdateMetricsResponse, error)
}

func (server retryMetricsServer) UpdateMetrics(ctx context.Context, request *metricspb.UpdateMetricsRequest) (*metricspb.UpdateMetricsResponse, error) {
	return server.handle(ctx, request)
}

func TestGRPCReportRetriesOnlyUnavailable(t *testing.T) {
	for _, initialCode := range []codes.Code{codes.Unavailable, codes.PermissionDenied} {
		t.Run(initialCode.String(), func(t *testing.T) {
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()

			var attempts atomic.Int32
			server := grpc.NewServer()
			metricspb.RegisterMetricsServer(server, retryMetricsServer{handle: func(ctx context.Context, request *metricspb.UpdateMetricsRequest) (*metricspb.UpdateMetricsResponse, error) {
				if ip := metadata.ValueFromIncomingContext(ctx, "x-real-ip"); len(ip) != 1 || ip[0] != "127.0.0.1" {
					t.Errorf("x-real-ip = %v, want [127.0.0.1]", ip)
				}
				batch := request.GetMetrics()
				if len(batch) != 1 || batch[0].GetId() != "PollCount" || batch[0].GetDelta() != 3 {
					t.Errorf("unexpected metrics batch: %v", batch)
				}
				if attempts.Add(1) == 1 {
					return nil, status.Error(initialCode, "first attempt")
				}
				return &metricspb.UpdateMetricsResponse{}, nil
			}})
			go server.Serve(listener)
			defer server.Stop()

			connection, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatal(err)
			}
			defer connection.Close()

			sender := newMetricsSender("", time.Second, 1, "", retry.NewPolicy(time.Millisecond))
			sender.grpcClient = metricspb.NewMetricsClient(connection)
			sender.grpcIP = "127.0.0.1"
			store := newMetricsStore()
			store.update(nil, map[string]int64{"PollCount": 3})

			wantCode, wantAttempts := codes.OK, int32(2)
			if initialCode == codes.PermissionDenied {
				wantCode, wantAttempts = codes.PermissionDenied, 1
			}
			err = sender.report(t.Context(), store)
			if status.Code(err) != wantCode || attempts.Load() != wantAttempts {
				t.Fatalf("first report = %v, attempts = %d, want %s and %d attempts", err, attempts.Load(), wantCode, wantAttempts)
			}
			if err := sender.report(t.Context(), store); err != nil || attempts.Load() != 2 {
				t.Fatalf("next report = %v, attempts = %d, want success and 2 total attempts", err, attempts.Load())
			}
		})
	}
}
