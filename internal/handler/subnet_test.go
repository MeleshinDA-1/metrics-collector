package handler_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/MeleshinDA-1/metrics-collector/internal/handler"
	"github.com/MeleshinDA-1/metrics-collector/internal/handler/health"
	"github.com/MeleshinDA-1/metrics-collector/internal/handler/metrics"
	"github.com/MeleshinDA-1/metrics-collector/internal/handler/middleware"
	"github.com/MeleshinDA-1/metrics-collector/internal/repository"
)

func TestMetricUpdatesRequireTrustedSubnet(t *testing.T) {
	storage := repository.NewMemStorage()
	router := handler.NewRouter(metrics.NewMetricsHandler(storage), health.NewPingHandler(nil), "")
	subnet := netip.MustParsePrefix("192.0.2.0/24")
	protected := middleware.RestrictMetricUpdates(router, subnet)
	unrestricted := middleware.RestrictMetricUpdates(router, netip.Prefix{})
	const batch = `[{"id":"requests","type":"counter","delta":2}]`

	for _, tc := range []struct {
		name   string
		server http.Handler
		method string
		path   string
		ip     string
		want   int
	}{
		{"trusted batch", protected, http.MethodPost, "/updates/", "192.0.2.1", http.StatusOK},
		{"outside subnet", protected, http.MethodPost, "/updates/", "198.51.100.1", http.StatusForbidden},
		{"missing IP", protected, http.MethodPost, "/update/counter/requests/2", "", http.StatusForbidden},
		{"invalid IP", protected, http.MethodPost, "/update/", "invalid", http.StatusForbidden},
		{"read", protected, http.MethodGet, "/value/counter/requests", "", http.StatusOK},
		{"unrestricted batch", unrestricted, http.MethodPost, "/updates/", "", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(batch))
			if tc.ip != "" {
				req.Header.Set("X-Real-IP", tc.ip)
			}
			response := httptest.NewRecorder()
			tc.server.ServeHTTP(response, req)
			if response.Code != tc.want {
				t.Fatalf("status %d, want %d. Body: %s", response.Code, tc.want, response.Body)
			}
		})
	}
	count, ok, err := storage.GetCounter(t.Context(), "requests")
	if err != nil || !ok || count != 4 {
		t.Fatalf("stored count = %d, found = %t, error = %v, want 4", count, ok, err)
	}
}
