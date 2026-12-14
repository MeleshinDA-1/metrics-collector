// Пакет server управляет серверами метрик, хранилищем и аудитом.
package server

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/MeleshinDA-1/metrics-collector/internal/audit"
	"github.com/MeleshinDA-1/metrics-collector/internal/config"
	"github.com/MeleshinDA-1/metrics-collector/internal/handler"
	"github.com/MeleshinDA-1/metrics-collector/internal/handler/health"
	"github.com/MeleshinDA-1/metrics-collector/internal/handler/metrics"
	"github.com/MeleshinDA-1/metrics-collector/internal/metriccrypto"
	"github.com/MeleshinDA-1/metrics-collector/internal/repository"
	"github.com/MeleshinDA-1/metrics-collector/internal/retry"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"golang.org/x/sync/errgroup"
)

const (
	requestReadTimeout  = 5 * time.Second
	requestDrainTimeout = 10 * time.Second
	shutdownTimeout     = 5 * time.Second
)

// Run инициализирует хранилище и аудит, обслуживает HTTP и gRPC до отмены ctx или ошибки.
// DSN PostgreSQL приоритетнее файлового хранения и требует миграций в ./migrations.
// Штатная остановка ждёт запросы в пределах срока, затем сохраняет снимок,
// если файловое хранение включено.
func Run(ctx context.Context, serverConfig config.ServerConfig) error {
	return runWithListeners(ctx, serverConfig, nil, nil)
}

func runWithListeners(ctx context.Context, serverConfig config.ServerConfig, httpListener, grpcListener net.Listener) error {
	var trustedSubnet netip.Prefix
	if serverConfig.TrustedSubnet != "" {
		var err error
		trustedSubnet, err = netip.ParsePrefix(serverConfig.TrustedSubnet)
		if err != nil {
			return fmt.Errorf("parse trusted subnet: %w", err)
		}
	}

	var private *rsa.PrivateKey
	if serverConfig.CryptoKey != "" {
		var err error
		private, err = metriccrypto.ReadPrivateKey(serverConfig.CryptoKey)
		if err != nil {
			return fmt.Errorf("load metrics private key: %w", err)
		}
	}
	ConfigureLogger(serverConfig)

	var observers []audit.Observer
	if serverConfig.AuditFile != "" {
		observer, err := audit.NewFileObserver(serverConfig.AuditFile)
		if err != nil {
			return err
		}
		defer observer.Close()
		observers = append(observers, observer)
	}
	if serverConfig.AuditURL != "" {
		observer, err := audit.NewHTTPObserver(serverConfig.AuditURL)
		if err != nil {
			return err
		}
		observers = append(observers, observer)
	}

	var pinger health.DBPinger
	var metricsEndpoints handler.MetricsEndpoints
	var flusher *Flusher
	var saveMetrics func(context.Context) error
	var metricsHandler *metrics.MetricsHandler
	defer func() {
		if metricsHandler == nil {
			return
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := metricsHandler.Close(shutdownCtx); err != nil {
			slog.Error("unable to finish metrics audit", "error", err)
		}
	}()

	switch {
	case serverConfig.PostgresConnectionString != "":
		if err := runMigrations(
			serverConfig.PostgresConnectionString,
		); err != nil {
			return fmt.Errorf("run database migrations: %w", err)
		}

		pool, err := initDB(
			serverConfig.PostgresConnectionString,
		)
		if err != nil {
			return fmt.Errorf("init database: %w", err)
		}
		defer pool.Close()

		pinger = pool
		metricsHandler = metrics.NewMetricsHandler(
			repository.NewDBMetricStorage(pool, retry.DefaultPolicy()),
			observers...,
		)
		metricsEndpoints = metricsHandler

	default:
		storage := repository.NewMemStorage()
		metricsHandler = metrics.NewMetricsHandler(storage, observers...)
		metricsEndpoints = metricsHandler

		if serverConfig.FileStoragePath != "" {
			fileRepository := &repository.FileMetricsRepository{
				FilePath: serverConfig.FileStoragePath,
			}

			if serverConfig.Restore {
				if err := fileRepository.Restore(ctx, storage); err != nil {
					return fmt.Errorf("restore metrics: %w", err)
				}
			}

			if serverConfig.StoreInterval == 0 {
				persistingHandler, err := metrics.NewPersistingMetricsHandler(metricsHandler, fileRepository)
				if err != nil {
					return err
				}
				metricsEndpoints = persistingHandler
			} else {
				flusher = NewFlusher(storage, fileRepository)
			}

			saveMetrics = func(ctx context.Context) error {
				return fileRepository.Flush(ctx, storage)
			}
		}
	}

	router := handler.NewRouterWithProtection(metricsEndpoints, health.NewPingHandler(pinger), serverConfig.Key, trustedSubnet, private)
	httpServer := &http.Server{
		Addr:        serverConfig.Address,
		Handler:     router,
		ReadTimeout: requestReadTimeout,
	}

	if httpListener == nil {
		address := httpServer.Addr
		if address == "" {
			address = ":http"
		}
		var err error
		httpListener, err = net.Listen("tcp", address)
		if err != nil {
			return fmt.Errorf("listen for HTTP: %w", err)
		}
	}
	defer httpListener.Close()
	if grpcListener == nil && serverConfig.GRPCAddress != "" {
		var err error
		grpcListener, err = net.Listen("tcp", serverConfig.GRPCAddress)
		if err != nil {
			return fmt.Errorf("listen for gRPC: %w", err)
		}
	}

	group, groupCtx := errgroup.WithContext(ctx)
	if grpcListener != nil {
		defer grpcListener.Close()
		var flush func(context.Context) error
		if serverConfig.StoreInterval == 0 {
			flush = saveMetrics
		}
		service := metrics.NewGRPCHandler(metricsHandler, flush)
		startGRPC(group, groupCtx, grpcListener, trustedSubnet, service)
	}
	if flusher != nil {
		group.Go(func() error {
			return flusher.Start(groupCtx, serverConfig)
		})
	}

	group.Go(func() error {
		if err := httpServer.Serve(httpListener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("run http server: %w", err)
		}

		return nil
	})

	group.Go(func() error {
		<-groupCtx.Done()
		drainCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), requestDrainTimeout)
		defer cancel()
		if err := httpServer.Shutdown(drainCtx); err != nil {
			return errors.Join(fmt.Errorf("drain HTTP requests: %w", err), httpServer.Close())
		}
		return nil
	})

	runErr := group.Wait()
	if saveMetrics == nil || (runErr != nil && ctx.Err() == nil) {
		return runErr
	}

	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	if err := saveMetrics(saveCtx); err != nil {
		return errors.Join(runErr, fmt.Errorf("save metrics on shutdown: %w", err))
	}

	return runErr
}

func runMigrations(connectionString string) error {
	databaseURL, err := url.Parse(connectionString)
	if err != nil {
		return fmt.Errorf("parse database URL: %w", err)
	}

	databaseURL.Scheme = "pgx5"

	migration, err := migrate.New(
		"file://migrations",
		databaseURL.String(),
	)
	if err != nil {
		return fmt.Errorf("create migrator: %w", err)
	}
	defer migration.Close()

	if err := migration.Up(); err != nil &&
		!errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}

	return nil
}
