package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/MeleshinDA-1/metrics-collector/internal/hash"
	"github.com/MeleshinDA-1/metrics-collector/internal/network"
)

const (
	requestTimeout = 3 * time.Second
	jsonMediaType  = "application/json"
	gzipEncoding   = "gzip"
)

type transportError struct {
	Err error
}

type reportBody struct {
	data     []byte
	encoding string
}

func (e *transportError) Error() string {
	return e.Err.Error()
}

func (e *transportError) Unwrap() error {
	return e.Err
}

func isRetriableSendError(err error) bool {
	var transportErr *transportError
	return errors.As(err, &transportErr)
}

func (sender *metricsSender) post(ctx context.Context, url string, body reportBody, signature string) error {
	return sender.retryPolicy.Do(ctx, func(ctx context.Context) error {
		return sender.doPost(ctx, url, body, signature)
	}, isRetriableSendError)
}

func (sender *metricsSender) doPost(ctx context.Context, url string, body reportBody, signature string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body.data))
	if err != nil {
		return err
	}

	port := req.URL.Port()
	if port == "" {
		port = "80"
		if req.URL.Scheme == "https" {
			port = "443"
		}
	}
	ip, err := localIP(ctx, net.JoinHostPort(req.URL.Hostname(), port))
	if err != nil {
		return &transportError{Err: fmt.Errorf("determine the agent IP: %w", err)}
	}
	req.Header.Set(network.RealIPHeader, ip)
	req.Header.Set("Content-Type", jsonMediaType)
	req.Header.Set("Content-Encoding", body.encoding)
	if signature != "" {
		req.Header.Set(hash.Header, signature)
	}

	resp, err := sender.httpClient.Do(req)
	if err != nil {
		return &transportError{Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	return nil
}

func normalizeServerAddress(serverAddress string) string {
	serverAddress = strings.TrimRight(serverAddress, "/")
	if strings.HasPrefix(serverAddress, "http://") || strings.HasPrefix(serverAddress, "https://") {
		return serverAddress
	}

	return "http://" + serverAddress
}
