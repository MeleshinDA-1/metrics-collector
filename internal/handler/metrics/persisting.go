package metrics

import (
	"errors"
	"net/http"

	"github.com/MeleshinDA-1/metrics-collector/internal/repository"
)

// PersistingMetricsHandler сохраняет снимок после успешного обновления, до аудита и ответа.
// Чтение выполняет MetricsHandler. Ошибка сохранения даёт 500 без отката обновления.
type PersistingMetricsHandler struct {
	*MetricsHandler
	metricsRepository repository.MetricsRepository
}

// NewPersistingMetricsHandler требует ненулевые обработчик и репозиторий снимков.
func NewPersistingMetricsHandler(
	metricsHandler *MetricsHandler,
	metricsRepository repository.MetricsRepository,
) (*PersistingMetricsHandler, error) {
	if metricsHandler == nil || metricsRepository == nil {
		return nil, errors.New("metrics handler and repository are required")
	}

	return &PersistingMetricsHandler{
		MetricsHandler:    metricsHandler,
		metricsRepository: metricsRepository,
	}, nil
}

func (handler *PersistingMetricsHandler) UpdateMetrics(res http.ResponseWriter, req *http.Request) {
	if status, err := handler.updateMetrics(req); err != nil {
		writeError(res, status, err)
		return
	}
	if err := handler.metricsRepository.Flush(req.Context(), handler.storage); err != nil {
		writeError(res, http.StatusInternalServerError, err)
		return
	}

	handler.auditMetrics(req.RemoteAddr, pathValue(req, "metricName"))
	res.WriteHeader(http.StatusOK)
}

func (handler *PersistingMetricsHandler) UpdateMetricsJSON(res http.ResponseWriter, req *http.Request) {
	requestMetric, status, err := handler.updateMetricsJSON(req)
	if err != nil {
		writeError(res, status, err)
		return
	}
	if err := handler.metricsRepository.Flush(req.Context(), handler.storage); err != nil {
		writeError(res, http.StatusInternalServerError, err)
		return
	}

	handler.auditMetrics(req.RemoteAddr, requestMetric.ID)
	writeMetricsJSON(res, requestMetric)
}

func (handler *PersistingMetricsHandler) UpdateBatchMetricsJSON(res http.ResponseWriter, req *http.Request) {
	requestMetrics, status, err := handler.updateBatchMetricsJSON(req)
	if err != nil {
		writeError(res, status, err)
		return
	}
	if err := handler.metricsRepository.Flush(req.Context(), handler.storage); err != nil {
		writeError(res, http.StatusInternalServerError, err)
		return
	}

	handler.auditBatch(req.RemoteAddr, requestMetrics)
	writeMetricsBatchJSON(res, requestMetrics)
}
