package agent

import (
	"context"

	"github.com/MeleshinDA-1/metrics-collector/internal/model"
	"github.com/MeleshinDA-1/metrics-collector/internal/network"
	metricspb "github.com/MeleshinDA-1/metrics-collector/internal/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func (sender *metricsSender) sendGRPCBatch(ctx context.Context, batch []model.Metrics) error {
	ctx = metadata.AppendToOutgoingContext(ctx, network.RealIPHeader, sender.grpcIP)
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

	return sender.retryPolicy.Do(ctx, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()

		_, err := sender.grpcClient.UpdateMetrics(ctx, request)
		return err
	}, func(err error) bool {
		return status.Code(err) == codes.Unavailable
	})
}
