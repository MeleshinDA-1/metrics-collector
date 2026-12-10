package server

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/MeleshinDA-1/metrics-collector/internal/config"
	"github.com/MeleshinDA-1/metrics-collector/internal/repository"
)

func TestShutdownSavesMetricsWhenClientStallsRequestBody(t *testing.T) {
	defer slog.SetDefault(slog.Default())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	path := filepath.Join(t.TempDir(), "metrics.json")
	done := make(chan struct{})
	var runErr error
	go func() {
		defer close(done)
		runErr = Run(ctx, config.ServerConfig{Address: address, StoreInterval: time.Hour, FileStoragePath: path})
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("server still running after client was closed")
		}
	}()

	client := &http.Client{Timeout: time.Second}
	defer client.CloseIdleConnections()
	url := "http://" + address
	deadline := time.Now().Add(3 * time.Second)
	for {
		response, err := client.Get(url + "/")
		if err == nil {
			response.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	response, err := client.Post(url+"/update/counter/PollCount/3", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d, want 200", response.StatusCode)
	}

	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(conn, "POST /update HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nExpect: 100-continue\r\nContent-Length: 100\r\n\r\n", address); err != nil {
		t.Fatal(err)
	}
	interim, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodPost})
	if err != nil {
		t.Fatalf("wait for server to start reading the body: %v", err)
	}
	interim.Body.Close()
	if interim.StatusCode != http.StatusContinue {
		t.Fatalf("interim status = %d, want 100", interim.StatusCode)
	}

	cancel()
	select {
	case <-done:
		if runErr != nil {
			t.Fatal(runErr)
		}
	case <-time.After(requestReadTimeout + 3*time.Second):
		t.Fatal("stalled request blocked shutdown")
	}

	saved := repository.NewMemStorage()
	file := repository.FileMetricsRepository{FilePath: path}
	if err := file.Restore(t.Context(), saved); err != nil {
		t.Fatal(err)
	}
	count, ok, err := saved.GetCounter(t.Context(), "PollCount")
	if err != nil || !ok || count != 3 {
		t.Fatalf("saved count = %d, found = %v, err = %v, want 3", count, ok, err)
	}
}
