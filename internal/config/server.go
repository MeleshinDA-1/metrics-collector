package config

import (
	"os"
	"time"
)

// ServerConfig настраивает HTTP-сервер, хранение, подписи и аудит.
// Непустой PostgresConnectionString выбирает PostgreSQL вместо файлового хранения.
type ServerConfig struct {
	Address     string `json:"address" env:"ADDRESS" flag:"a,default=localhost:8080" usage:"HTTP server address"`
	GRPCAddress string `json:"grpc_address" env:"GRPC_ADDRESS" flag:"grpc-address,default=" usage:"gRPC listen address"`
	// Нулевой StoreInterval сохраняет каждое обновление.
	// Отрицательное значение отключает периодическую запись, но не запись при остановке.
	StoreInterval time.Duration `json:"store_interval" env:"STORE_INTERVAL" flag:"i,default=300s" usage:"metrics store interval"`
	// FileStoragePath задаёт путь к снимку; пустой путь отключает файловое хранение.
	FileStoragePath          string `json:"store_file" env:"FILE_STORAGE_PATH" flag:"f,default=metricsDataDefault" usage:"metrics storage path"`
	Restore                  bool   `json:"restore" env:"RESTORE" flag:"r,default=true" usage:"should load metrics data from storage"`
	PostgresConnectionString string `json:"database_dsn" env:"DATABASE_DSN" flag:"d,default=" usage:"database connection string"`
	// Key включает подпись ответов и проверку переданных подписей запросов.
	Key           string `json:"key" env:"KEY" flag:"k,default=" usage:"key used to verify request signatures"`
	AuditFile     string `json:"audit_file" env:"AUDIT_FILE" flag:"audit-file,default=" usage:"audit JSONL file path (empty disables file audit)"`
	AuditURL      string `json:"audit_url" env:"AUDIT_URL" flag:"audit-url,default=" usage:"audit receiver URL (empty disables HTTP audit)"`
	CryptoKey     string `json:"crypto_key" env:"CRYPTO_KEY" flag:"crypto-key,default=" usage:"path to the RSA private key in PEM format"`
	TrustedSubnet string `json:"trusted_subnet" env:"TRUSTED_SUBNET" flag:"t,default=" usage:"trusted subnet in CIDR notation"`
}

func ParseServerConfig() (ServerConfig, error) {
	return ParseConfig[ServerConfig](os.Args[1:])
}
