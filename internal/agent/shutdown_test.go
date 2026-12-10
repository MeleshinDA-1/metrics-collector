package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/MeleshinDA-1/metrics-collector/internal/retry"
)

func TestShutdownSendsCollectedMetricsWithoutWaitingForHungCollector(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(chan metricsSnapshot, 1)
	ready <- metricsSnapshot{counters: map[string]int64{"PollCount": 3}}
	close(ready)

	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	stalled := runCollector(ctx, time.Hour, 100*time.Millisecond, func(context.Context) (metricsSnapshot, error) {
		close(started)
		<-release
		return metricsSnapshot{}, nil
	})

	reports := make(chan int64, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		batch, err := decodeGzipMetricsBatch(r.Body)
		if err != nil || len(batch) != 1 || batch[0].ID != "PollCount" || batch[0].Delta == nil {
			t.Errorf("invalid final batch: %v, %v", batch, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reports <- *batch[0].Delta
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	sender := newMetricsSender(server.URL, time.Hour, 1, "", retry.NewPolicy())
	done := make(chan error, 1)
	go func() { done <- sendCollectedMetrics(ctx, sender, fanIn(ready, stalled)) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("collector did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("hung collector blocked the final report")
	}
	select {
	case delta := <-reports:
		if delta != 3 {
			t.Fatalf("final delta = %d, want 3", delta)
		}
	default:
		t.Fatal("no final report")
	}
}

func TestShutdownCompletesSendingAndFlushesPendingCounters(t *testing.T) {
	reports := make(chan int64, 4)
	requestCanceled := make(chan struct{}, 1)
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		batch, err := decodeGzipMetricsBatch(r.Body)
		if err != nil || len(batch) != 1 || batch[0].ID != "PollCount" || batch[0].Delta == nil {
			t.Errorf("invalid batch: %v, %v", batch, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		delta := *batch[0].Delta
		reports <- delta
		if delta == 1 {
			select {
			case <-gate:
			case <-r.Context().Done():
				requestCanceled <- struct{}{}
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	defer release()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	collected := make(chan metricsSnapshot, 2)
	closeCollection := sync.OnceFunc(func() { close(collected) })
	defer closeCollection()
	collected <- metricsSnapshot{counters: map[string]int64{"PollCount": 1}}

	sender := newMetricsSender(server.URL, 20*time.Millisecond, 1, "", retry.NewPolicy())
	done := make(chan error, 1)
	go func() { done <- sendCollectedMetrics(ctx, sender, collected) }()
	select {
	case delta := <-reports:
		if delta != 1 {
			t.Fatalf("first delta = %d, want 1", delta)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no scheduled request")
	}

	cancel()
	collected <- metricsSnapshot{counters: map[string]int64{"PollCount": 2}}
	closeCollection()
	select {
	case <-requestCanceled:
		t.Fatal("in-flight request was canceled on shutdown")
	case err := <-done:
		t.Fatalf("shutdown completed before the server replied: %v", err)
	case <-time.After(40 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agent did not finish sending")
	}
	if len(reports) != 1 {
		t.Fatalf("remaining reports = %d, want 1", len(reports))
	}
	if delta := <-reports; delta != 2 {
		t.Fatalf("final delta = %d, want 2", delta)
	}
}
