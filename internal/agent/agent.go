// Пакет agent собирает метрики Go и системы и отправляет их пакетами.
package agent

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/MeleshinDA-1/metrics-collector/internal/config"
	"github.com/MeleshinDA-1/metrics-collector/internal/metriccrypto"
	metricspb "github.com/MeleshinDA-1/metrics-collector/internal/proto"
	"github.com/MeleshinDA-1/metrics-collector/internal/retry"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const shutdownTimeout = 25 * time.Second

// Run собирает и отправляет метрики, при отмене ctx досылает накопленные данные.
func Run(ctx context.Context, agentConfig config.AgentConfig) error {
	sender := newMetricsSender(
		agentConfig.ServerAddress,
		agentConfig.ReportInterval,
		agentConfig.RateLimit,
		agentConfig.Key,
		retry.DefaultPolicy(),
	)
	if agentConfig.GRPCAddress != "" {
		if _, _, err := net.SplitHostPort(agentConfig.GRPCAddress); err != nil {
			return fmt.Errorf("parse gRPC server address: %w", err)
		}
		ip, err := localIP(ctx, agentConfig.GRPCAddress)
		if err != nil {
			return fmt.Errorf("determine the agent IP: %w", err)
		}
		connection, err := grpc.NewClient(agentConfig.GRPCAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return fmt.Errorf("initialize gRPC client: %w", err)
		}
		defer connection.Close()
		sender.grpcClient = metricspb.NewMetricsClient(connection)
		sender.grpcIP = ip
	} else if agentConfig.CryptoKey != "" {
		public, err := metriccrypto.ReadPublicKey(agentConfig.CryptoKey)
		if err != nil {
			return fmt.Errorf("load metrics public key: %w", err)
		}
		sender.publicKey = public
	}

	collected := fanIn(
		runRuntimeCollector(ctx, agentConfig.PollInterval),
		runSystemCollector(ctx, agentConfig.PollInterval),
	)

	return sendCollectedMetrics(ctx, sender, collected)
}

func sendCollectedMetrics(ctx context.Context, sender *metricsSender, collected <-chan metricsSnapshot) error {
	store := newMetricsStore()
	collectedDone := make(chan struct{})
	go func() {
		defer close(collectedDone)
		storeCollectedMetrics(store, collected)
	}()

	sender.run(ctx, store)
	<-collectedDone

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := sender.report(shutdownCtx, store); err != nil {
		return fmt.Errorf("send remaining metrics on shutdown: %w", err)
	}
	return nil
}

func storeCollectedMetrics(store *metricsStore, collected <-chan metricsSnapshot) {
	for snapshot := range collected {
		store.update(snapshot.gauges, snapshot.counters)
	}
}

func fanIn(collectors ...<-chan metricsSnapshot) <-chan metricsSnapshot {
	merged := make(chan metricsSnapshot)

	var running sync.WaitGroup
	for _, collected := range collectors {
		running.Add(1)
		go func() {
			defer running.Done()

			for snapshot := range collected {
				merged <- snapshot
			}
		}()
	}

	go func() {
		running.Wait()
		close(merged)
	}()

	return merged
}
