// Пакет handler объединяет HTTP-маршруты метрик и проверки БД, журналирование, gzip и подписи.
package handler

import (
	"crypto/rsa"
	"net/http"
	"net/netip"

	"github.com/MeleshinDA-1/metrics-collector/internal/handler/middleware"
	"github.com/gorilla/mux"
)

// MetricsEndpoints задаёт обработчики HTTP API метрик.
type MetricsEndpoints interface {
	ListMetrics(http.ResponseWriter, *http.Request)
	UpdateMetrics(http.ResponseWriter, *http.Request)
	UpdateMetricsJSON(http.ResponseWriter, *http.Request)
	UpdateBatchMetricsJSON(http.ResponseWriter, *http.Request)
	ValueMetrics(http.ResponseWriter, *http.Request)
	ValueMetricsJSON(http.ResponseWriter, *http.Request)
}

// PingEndpoints задаёт обработчик проверки БД.
type PingEndpoints interface {
	PingDB(http.ResponseWriter, *http.Request)
}

// NewRouter регистрирует маршруты метрик и проверки БД с журналированием, gzip и HMAC.
// Обработчики не должны быть nil.
// Пустой signingKey отключает HMAC.
func NewRouter(
	metricsEndpoints MetricsEndpoints,
	pingEndpoints PingEndpoints,
	signingKey string,
) http.Handler {
	return NewRouterWithProtection(metricsEndpoints, pingEndpoints, signingKey, netip.Prefix{}, nil)
}

func NewRouterWithProtection(
	metricsEndpoints MetricsEndpoints,
	pingEndpoints PingEndpoints,
	signingKey string,
	subnet netip.Prefix,
	privateKey *rsa.PrivateKey,
) http.Handler {
	router := mux.NewRouter()
	sign := middleware.SigningMiddleware(signingKey)
	wrap := func(next http.Handler) http.Handler {
		return middleware.LoggingMiddleware(middleware.CompressingMiddleware(sign(next)))
	}

	router.NotFoundHandler = wrap(http.NotFoundHandler())
	router.MethodNotAllowedHandler = wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	registerMetricsRoutes(router, metricsEndpoints, wrap, subnet, privateKey)
	registerPingRoutes(router, pingEndpoints, wrap)
	return router
}

func registerMetricsRoutes(
	r *mux.Router,
	metricsEndpoints MetricsEndpoints,
	wrap mux.MiddlewareFunc,
	subnet netip.Prefix,
	privateKey *rsa.PrivateKey,
) {
	updateJSON := middleware.RequireTrustedSubnet(wrap(http.HandlerFunc(metricsEndpoints.UpdateMetricsJSON)), subnet)
	updatePath := middleware.RequireTrustedSubnet(wrap(http.HandlerFunc(metricsEndpoints.UpdateMetrics)), subnet)
	updateBatch := wrap(http.HandlerFunc(metricsEndpoints.UpdateBatchMetricsJSON))
	if privateKey != nil {
		updateBatch = middleware.DecryptMetrics(privateKey, updateBatch)
	}
	updateBatch = middleware.RequireTrustedSubnet(updateBatch, subnet)

	r.Handle("/", wrap(http.HandlerFunc(metricsEndpoints.ListMetrics))).Methods(http.MethodGet)
	r.Handle("/update", updateJSON).Methods(http.MethodPost)
	r.Handle("/update/", updateJSON).Methods(http.MethodPost)
	r.Handle("/updates/", updateBatch).Methods(http.MethodPost)
	r.Handle("/value", wrap(http.HandlerFunc(metricsEndpoints.ValueMetricsJSON))).Methods(http.MethodPost)
	r.Handle("/value/", wrap(http.HandlerFunc(metricsEndpoints.ValueMetricsJSON))).Methods(http.MethodPost)
	r.Handle("/update/{metricType}/{metricName}/{metricValue}", updatePath).Methods(http.MethodPost)
	r.Handle("/value/{metricType}/{metricName}", wrap(http.HandlerFunc(metricsEndpoints.ValueMetrics))).Methods(http.MethodGet)
}

func registerPingRoutes(r *mux.Router, pingEndpoints PingEndpoints, wrap mux.MiddlewareFunc) {
	ping := wrap(http.HandlerFunc(pingEndpoints.PingDB))
	r.Handle("/ping", ping).Methods(http.MethodGet)
	r.Handle("/ping/", ping).Methods(http.MethodGet)
}
