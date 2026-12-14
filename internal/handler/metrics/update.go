package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/MeleshinDA-1/metrics-collector/internal/model"
)

// UpdateMetrics обрабатывает POST /update/{metricType}/{metricName}/{metricValue}.
// Заменяет gauge или прибавляет delta к counter; возвращает 200 с пустым телом.
// Неверные типы и значения дают 400, ошибки хранилища дают 500. Переменные пути задаёт роутер.
func (handler *MetricsHandler) UpdateMetrics(res http.ResponseWriter, req *http.Request) {
	if status, err := handler.updateMetrics(req); err != nil {
		writeError(res, status, err)
		return
	}

	handler.auditMetrics(req.RemoteAddr, pathValue(req, "metricName"))
	res.WriteHeader(http.StatusOK)
}

func (handler *MetricsHandler) updateMetrics(req *http.Request) (int, error) {
	metricType := pathValue(req, "metricType")
	metricName := pathValue(req, "metricName")
	metricValue := pathValue(req, "metricValue")

	switch metricType {
	case "counter":
		value, err := strconv.ParseInt(metricValue, 10, 64)
		if err != nil {
			return http.StatusBadRequest, err
		}
		if _, err := handler.storage.AddCounter(req.Context(), metricName, value); err != nil {
			return http.StatusInternalServerError, err
		}
	case "gauge":
		value, err := strconv.ParseFloat(metricValue, 64)
		if err != nil {
			return http.StatusBadRequest, err
		}
		if err := handler.storage.SetGauge(req.Context(), metricName, value); err != nil {
			return http.StatusInternalServerError, err
		}
	default:
		return http.StatusBadRequest, fmt.Errorf("unknown metric type \"%s\"", metricType)
	}

	return http.StatusOK, nil
}

// UpdateMetricsJSON обрабатывает POST /update/ с JSON model.Metrics.
// Counter требует delta, gauge требует value, включая нулевые значения.
// Возвращает 200 с сохранённым gauge или итогом counter в JSON.
// Неверный JSON, тип или отсутствие значения дают 400; сбой хранилища даёт 500.
func (handler *MetricsHandler) UpdateMetricsJSON(res http.ResponseWriter, req *http.Request) {
	requestMetric, status, err := handler.updateMetricsJSON(req)
	if err != nil {
		writeError(res, status, err)
		return
	}

	handler.auditMetrics(req.RemoteAddr, requestMetric.ID)
	writeMetricsJSON(res, requestMetric)
}

func (handler *MetricsHandler) updateMetricsJSON(req *http.Request) (model.Metrics, int, error) {
	var requestMetric model.Metrics
	if err := json.NewDecoder(req.Body).Decode(&requestMetric); err != nil {
		return model.Metrics{}, http.StatusBadRequest, err
	}

	switch requestMetric.MType {
	case "counter":
		if requestMetric.Delta == nil {
			return model.Metrics{}, http.StatusBadRequest, fmt.Errorf("delta is required")
		}
		value, err := handler.storage.AddCounter(req.Context(), requestMetric.ID, *requestMetric.Delta)
		if err != nil {
			return model.Metrics{}, http.StatusInternalServerError, err
		}
		requestMetric.Delta = &value
		requestMetric.Value = nil
	case "gauge":
		if requestMetric.Value == nil {
			return model.Metrics{}, http.StatusBadRequest, fmt.Errorf("value is required")
		}
		if err := handler.storage.SetGauge(req.Context(), requestMetric.ID, *requestMetric.Value); err != nil {
			return model.Metrics{}, http.StatusInternalServerError, err
		}
		requestMetric.Delta = nil
	default:
		return model.Metrics{}, http.StatusBadRequest, fmt.Errorf("unknown metric type \"%s\"", requestMetric.MType)
	}

	return requestMetric, http.StatusOK, nil
}

// UpdateBatchMetricsJSON принимает непустой JSON-массив метрик по POST /updates/.
// Проверяет весь пакет до записи; возвращает 200 с исходным массивом, содержащим приращения counter.
// Неверный пакет даёт 400, сбой хранилища даёт 500.
func (handler *MetricsHandler) UpdateBatchMetricsJSON(res http.ResponseWriter, req *http.Request) {
	requestMetrics, status, err := handler.updateBatchMetricsJSON(req)
	if err != nil {
		writeError(res, status, err)
		return
	}

	handler.auditBatch(req.RemoteAddr, requestMetrics)
	writeMetricsBatchJSON(res, requestMetrics)
}

func (handler *MetricsHandler) updateBatchMetricsJSON(req *http.Request) ([]model.Metrics, int, error) {
	var requestMetrics []model.Metrics
	if err := json.NewDecoder(req.Body).Decode(&requestMetrics); err != nil {
		return nil, http.StatusBadRequest, err
	}
	status, err := handler.updateBatch(req.Context(), requestMetrics)
	return requestMetrics, status, err
}

func (handler *MetricsHandler) updateBatch(ctx context.Context, requestMetrics []model.Metrics) (int, error) {
	if len(requestMetrics) == 0 {
		return http.StatusBadRequest, fmt.Errorf("batch is empty")
	}

	for _, metric := range requestMetrics {
		switch metric.MType {
		case model.Counter:
			if metric.Delta == nil {
				return http.StatusBadRequest, fmt.Errorf("delta is required for %q", metric.ID)
			}
		case model.Gauge:
			if metric.Value == nil {
				return http.StatusBadRequest, fmt.Errorf("value is required for %q", metric.ID)
			}
		default:
			return http.StatusBadRequest, fmt.Errorf("unknown metric type \"%s\"", metric.MType)
		}
	}

	if err := handler.storage.UpdateBatch(ctx, requestMetrics); err != nil {
		return http.StatusInternalServerError, err
	}

	return http.StatusOK, nil
}

func writeMetricsJSON(res http.ResponseWriter, metric model.Metrics) {
	res.Header().Set("Content-Type", "application/json")
	res.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(res).Encode(metric); err != nil {
		return
	}
}

func writeMetricsBatchJSON(res http.ResponseWriter, metrics []model.Metrics) {
	res.Header().Set("Content-Type", "application/json")
	res.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(res).Encode(metrics); err != nil {
		return
	}
}
