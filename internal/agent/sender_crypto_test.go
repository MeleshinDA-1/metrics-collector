package agent

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/MeleshinDA-1/metrics-collector/internal/handler"
	"github.com/MeleshinDA-1/metrics-collector/internal/handler/health"
	"github.com/MeleshinDA-1/metrics-collector/internal/handler/metrics"
	"github.com/MeleshinDA-1/metrics-collector/internal/metriccrypto"
	"github.com/MeleshinDA-1/metrics-collector/internal/model"
	"github.com/MeleshinDA-1/metrics-collector/internal/repository"
	"github.com/MeleshinDA-1/metrics-collector/internal/retry"
)

func TestEncryptedReportsPreserveGzipAndSignature(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const signingKey = "test-key"
	storage := repository.NewMemStorage()
	subnet := netip.MustParsePrefix("127.0.0.0/8")
	router := handler.NewRouterWithProtection(metrics.NewMetricsHandler(storage), health.NewPingHandler(nil), signingKey, subnet, private)
	server := httptest.NewServer(router)
	defer server.Close()

	sender := newMetricsSender(server.URL, time.Second, 1, signingKey, retry.NewPolicy())
	sender.publicKey = &private.PublicKey
	delta := int64(2)
	batch := []model.Metrics{{ID: "PollCount", MType: model.Counter, Delta: &delta}}
	for range 2 {
		if err := sender.sendBatch(t.Context(), batch); err != nil {
			t.Fatalf("send encrypted batch: %v", err)
		}
	}
	sender.publicKey = nil
	if err := sender.sendBatch(t.Context(), batch); err == nil {
		t.Fatal("server accepted an unencrypted batch")
	}

	body, err := metriccrypto.Encrypt(&private.PublicKey, []byte("tampered metric"))
	if err != nil {
		t.Fatal(err)
	}
	body[len(body)-1] ^= 1
	request := httptest.NewRequest(http.MethodPost, "/updates/", bytes.NewReader(body))
	request.Header.Set("X-Real-IP", "127.0.0.1")
	request.Header.Set("Content-Encoding", metriccrypto.ContentEncoding)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("tampered batch: status = %d, want 400", response.Code)
	}

	value, ok, err := storage.GetCounter(t.Context(), "PollCount")
	if err != nil || !ok || value != 4 {
		t.Fatalf("stored counter = %d, found = %v, error = %v; want 4", value, ok, err)
	}
}
