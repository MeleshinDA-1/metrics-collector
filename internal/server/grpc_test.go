package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/MeleshinDA-1/metrics-collector/internal/config"
	metricspb "github.com/MeleshinDA-1/metrics-collector/internal/proto"
	"github.com/MeleshinDA-1/metrics-collector/internal/repository"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestGRPCUpdatesReachHTTPStorage(t *testing.T) {
	defer slog.SetDefault(slog.Default())
	httpListener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer httpListener.Close()
	grpcListener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer grpcListener.Close()
	httpAddress, grpcAddress := httpListener.Addr().String(), grpcListener.Addr().String()

	runCtx, stop := context.WithCancel(t.Context())
	path := filepath.Join(t.TempDir(), "metrics.json")
	done := make(chan error, 1)
	go func() {
		done <- runWithListeners(runCtx, config.ServerConfig{
			Address: httpAddress, GRPCAddress: grpcAddress,
			TrustedSubnet: "127.0.0.0/8", FileStoragePath: path,
		}, httpListener, grpcListener)
	}()
	defer func() {
		stop()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("server did not shut down")
		}
	}()

	connection, err := grpc.NewClient(grpcAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	client := metricspb.NewMetricsClient(connection)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	batch := &metricspb.UpdateMetricsRequest{Metrics: []*metricspb.Metric{
		{Id: "requests", Type: metricspb.Metric_COUNTER, Delta: 3},
		{Id: "empty", Type: metricspb.Metric_GAUGE, Value: 0},
	}}
	trusted := metadata.AppendToOutgoingContext(ctx, "x-real-ip", "127.0.0.1")
	outside := metadata.AppendToOutgoingContext(ctx, "x-real-ip", "192.0.2.1")
	for _, test := range []struct {
		ctx  context.Context
		want codes.Code
	}{
		{outside, codes.PermissionDenied},
		{trusted, codes.OK},
		{ctx, codes.PermissionDenied},
		{trusted, codes.OK},
	} {
		_, err := client.UpdateMetrics(test.ctx, batch, grpc.WaitForReady(true))
		if status.Code(err) != test.want {
			t.Fatalf("UpdateMetrics returned %v, want %s", err, test.want)
		}
	}

	httpClient := http.Client{Timeout: time.Second}
	response, err := httpClient.Get("http://" + httpAddress + "/value/counter/requests")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || string(body) != "6" {
		t.Fatalf("HTTP response = %d %q, read error = %v; want 200 and 6", response.StatusCode, body, err)
	}

	saved := repository.NewMemStorage()
	file := repository.FileMetricsRepository{FilePath: path}
	if err := file.Restore(ctx, saved); err != nil {
		t.Fatal(err)
	}
	value, ok, err := saved.GetGauge(ctx, "empty")
	if err != nil || !ok || value != 0 {
		t.Fatalf("saved gauge = %v, found = %t, error = %v; want 0", value, ok, err)
	}
}
