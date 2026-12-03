package config

import "os"

// ServerConfig настраивает HTTP-сервер, хранение, подписи и аудит.
// Непустой PostgresConnectionString выбирает PostgreSQL вместо файлового хранения.
type ServerConfig struct {
	Address string `env:"ADDRESS" flag:"a,default=localhost:8080" usage:"HTTP server address"`
	// StoreInterval задаёт интервал записи в файл в секундах; 0 сохраняет каждое обновление.
	// Отрицательное значение отключает периодическую запись, но не запись при остановке.
	StoreInterval int `env:"STORE_INTERVAL" flag:"i,default=300" usage:"metrics store interval in seconds"`
	// FileStoragePath задаёт путь к снимку; пустой путь отключает файловое хранение.
	FileStoragePath          string `env:"FILE_STORAGE_PATH" flag:"f,default=metricsDataDefault" usage:"metrics storage path"`
	Restore                  bool   `env:"RESTORE" flag:"r,default=true" usage:"should load metrics data from storage"`
	PostgresConnectionString string `env:"DATABASE_DSN" flag:"d,default=" usage:"database connection string"`
	// Key включает подпись ответов и проверку переданных подписей запросов.
	Key       string `env:"KEY" flag:"k,default=" usage:"key used to verify request signatures"`
	AuditFile string `env:"AUDIT_FILE" flag:"audit-file,default=" usage:"audit JSONL file path (empty disables file audit)"`
	AuditURL  string `env:"AUDIT_URL" flag:"audit-url,default=" usage:"audit receiver URL (empty disables HTTP audit)"`
	CryptoKey string `env:"CRYPTO_KEY" flag:"crypto-key,default=" usage:"path to the RSA private key in PEM format"`
}

func ParseServerConfig() (ServerConfig, error) {
	return ParseConfig[ServerConfig](os.Args[1:])
}
