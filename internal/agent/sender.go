package agent

import (
	"context"
	"crypto/rsa"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/MeleshinDA-1/metrics-collector/internal/hash"
	"github.com/MeleshinDA-1/metrics-collector/internal/metriccrypto"
	"github.com/MeleshinDA-1/metrics-collector/internal/model"
	metricspb "github.com/MeleshinDA-1/metrics-collector/internal/proto"
	"github.com/MeleshinDA-1/metrics-collector/internal/retry"
)

type metricsSender struct {
	httpClient     *http.Client
	updatesURL     string
	reportInterval time.Duration
	rateLimit      int
	signingKey     string
	publicKey      *rsa.PublicKey
	retryPolicy    retry.Policy
	grpcClient     metricspb.MetricsClient
	grpcAddress    string
}

func newMetricsSender(
	serverAddress string,
	reportInterval time.Duration,
	rateLimit int,
	signingKey string,
	retryPolicy retry.Policy,
) *metricsSender {
	if rateLimit < 1 {
		rateLimit = 1
	}

	return &metricsSender{
		httpClient: &http.Client{
			Timeout: requestTimeout,
		},
		updatesURL:     normalizeServerAddress(serverAddress) + "/updates/",
		reportInterval: reportInterval,
		rateLimit:      rateLimit,
		signingKey:     signingKey,
		retryPolicy:    retryPolicy,
	}
}

func (sender *metricsSender) run(ctx context.Context, store *metricsStore) {
	reports := make(chan struct{}, sender.rateLimit)
	sendCtx, cancelSend := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelSend()

	var workers sync.WaitGroup
	for worker := 1; worker <= sender.rateLimit; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()

			sender.runWorker(ctx, sendCtx, worker, reports, store)
		}()
	}

	sender.scheduleReports(ctx, reports)
	timeout := time.AfterFunc(shutdownTimeout, cancelSend)
	defer timeout.Stop()
	workers.Wait()
}

func (sender *metricsSender) runWorker(
	ctx context.Context,
	sendCtx context.Context,
	worker int,
	reports <-chan struct{},
	store *metricsStore,
) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-reports:
			if !ok || ctx.Err() != nil {
				return
			}

			if err := sender.report(sendCtx, store); err != nil {
				slog.Error("failed to report metrics", "worker", worker, "error", err)
			}
		}
	}
}

func (sender *metricsSender) scheduleReports(ctx context.Context, reports chan<- struct{}) {
	defer close(reports)

	ticker := time.NewTicker(sender.reportInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			select {
			case reports <- struct{}{}:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (sender *metricsSender) report(ctx context.Context, store *metricsStore) error {
	snapshot := store.drain()

	metrics := buildBatch(snapshot)
	if len(metrics) == 0 {
		return nil
	}

	if err := sender.sendBatch(ctx, metrics); err != nil {
		store.restoreCounters(snapshot.counters)
		return err
	}

	return nil
}

func buildBatch(snapshot metricsSnapshot) []model.Metrics {
	metrics := make([]model.Metrics, 0, len(snapshot.gauges)+len(snapshot.counters))

	for metricName, metricValue := range snapshot.gauges {
		value := metricValue
		metrics = append(metrics, model.Metrics{
			ID:    metricName,
			MType: model.Gauge,
			Value: &value,
		})
	}
	for metricName, metricValue := range snapshot.counters {
		delta := metricValue
		metrics = append(metrics, model.Metrics{
			ID:    metricName,
			MType: model.Counter,
			Delta: &delta,
		})
	}

	return metrics
}

func (sender *metricsSender) sendBatch(ctx context.Context, metrics []model.Metrics) error {
	if sender.grpcClient != nil {
		return sender.sendGRPCBatch(ctx, metrics)
	}

	payload, err := buildRequestBody(encodeJSON(metrics))
	if err != nil {
		return err
	}

	body, err := buildRequestBody(withGzipCompression(writeRaw(payload)))
	if err != nil {
		return err
	}
	prepared := reportBody{data: body, encoding: gzipEncoding}

	var signature string
	if sender.signingKey != "" {
		signature = hash.Sign(payload, sender.signingKey)
	}
	if sender.publicKey != nil {
		encrypted, err := metriccrypto.Encrypt(sender.publicKey, prepared.data)
		if err != nil {
			return fmt.Errorf("encrypt metrics: %w", err)
		}
		prepared = reportBody{data: encrypted, encoding: metriccrypto.ContentEncoding}
	}

	return sender.post(ctx, sender.updatesURL, prepared, signature)
}
