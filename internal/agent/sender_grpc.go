package agent

import (
	"context"
	"fmt"

	"github.com/MeleshinDA-1/metrics-collector/internal/model"
	"github.com/MeleshinDA-1/metrics-collector/internal/network"
	metricspb "github.com/MeleshinDA-1/metrics-collector/internal/proto"
	"google.golang.org/grpc/metadata"
)

func (sender *metricsSender) sendGRPCBatch(ctx context.Context, batch []model.Metrics) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	ip, err := localIP(ctx, sender.grpcAddress)
	if err != nil {
		return fmt.Errorf("determine the agent IP: %w", err)
	}
	ctx = metadata.AppendToOutgoingContext(ctx, network.RealIPHeader, ip)
	request := &metricspb.UpdateMetricsRequest{Metrics: make([]*metricspb.Metric, 0, len(batch))}
	for _, metric := range batch {
		entry := &metricspb.Metric{Id: metric.ID}
		switch metric.MType {
		case model.Counter:
			entry.Type = metricspb.Metric_COUNTER
			entry.Delta = *metric.Delta
		case model.Gauge:
			entry.Type = metricspb.Metric_GAUGE
			entry.Value = *metric.Value
		}
		request.Metrics = append(request.Metrics, entry)
	}

	_, err = sender.grpcClient.UpdateMetrics(ctx, request)
	return err
}
