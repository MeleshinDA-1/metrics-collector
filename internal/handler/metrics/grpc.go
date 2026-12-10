package metrics

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/MeleshinDA-1/metrics-collector/internal/model"
	metricspb "github.com/MeleshinDA-1/metrics-collector/internal/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type GRPCHandler struct {
	metricspb.UnimplementedMetricsServer
	metrics *MetricsHandler
	flush   func(context.Context) error
}

func NewGRPCHandler(metrics *MetricsHandler, flush func(context.Context) error) *GRPCHandler {
	return &GRPCHandler{metrics: metrics, flush: flush}
}

func (handler *GRPCHandler) UpdateMetrics(ctx context.Context, request *metricspb.UpdateMetricsRequest) (*metricspb.UpdateMetricsResponse, error) {
	batch := make([]model.Metrics, 0, len(request.GetMetrics()))
	for _, entry := range request.GetMetrics() {
		if entry == nil {
			return nil, status.Error(codes.InvalidArgument, "missing metric")
		}
		metric := model.Metrics{ID: entry.GetId()}
		switch entry.GetType() {
		case metricspb.Metric_COUNTER:
			delta := entry.GetDelta()
			metric.MType, metric.Delta = model.Counter, &delta
		case metricspb.Metric_GAUGE:
			value := entry.GetValue()
			metric.MType, metric.Value = model.Gauge, &value
		default:
			return nil, status.Errorf(codes.InvalidArgument, "unknown metric type for %q: %d", entry.GetId(), entry.GetType())
		}
		batch = append(batch, metric)
	}
	if code, err := handler.metrics.updateBatch(ctx, batch); err != nil {
		if code == http.StatusBadRequest {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		slog.ErrorContext(ctx, "unable to update metrics", "error", err)
		return nil, status.Error(codes.Internal, "unable to update metrics")
	}
	if handler.flush != nil {
		if err := handler.flush(ctx); err != nil {
			slog.ErrorContext(ctx, "unable to save metrics", "error", err)
			return nil, status.Error(codes.Internal, "unable to save metrics")
		}
	}

	var remoteAddr string
	if client, ok := peer.FromContext(ctx); ok && client.Addr != nil {
		remoteAddr = client.Addr.String()
	}
	handler.metrics.auditBatch(remoteAddr, batch)
	return &metricspb.UpdateMetricsResponse{}, nil
}
