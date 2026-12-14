package config

import (
	"fmt"
	"os"
	"time"
)

// AgentConfig настраивает сбор и отправку метрик.
type AgentConfig struct {
	// ServerAddress задаёт host:port или базовый HTTP(S) URL. Без схемы используется HTTP.
	ServerAddress  string        `json:"address" env:"ADDRESS" flag:"a,default=localhost:8080" usage:"HTTP server address"`
	GRPCAddress    string        `json:"grpc_address" env:"GRPC_ADDRESS" flag:"grpc-address,default=" usage:"gRPC server address"`
	ReportInterval time.Duration `json:"report_interval" env:"REPORT_INTERVAL" flag:"r,default=10s" usage:"metrics report interval"`
	PollInterval   time.Duration `json:"poll_interval" env:"POLL_INTERVAL" flag:"p,default=2s" usage:"metrics poll interval"`
	// Key задаёт ключ HMAC запросов; пустой ключ отключает подпись.
	Key       string `json:"key" env:"KEY" flag:"k,default=" usage:"key used to sign outgoing requests"`
	RateLimit int    `json:"rate_limit" env:"RATE_LIMIT" flag:"l,default=1" usage:"maximum number of simultaneous requests to the server"`
	CryptoKey string `json:"crypto_key" env:"CRYPTO_KEY" flag:"crypto-key,default=" usage:"path to the RSA public key in PEM format"`
}

// ParseAgentConfig читает os.Args и окружение, проверяет положительность интервалов
// и RateLimit не меньше 1.
func ParseAgentConfig() (AgentConfig, error) {
	agentConfig, err := ParseConfig[AgentConfig](os.Args[1:])
	if err != nil {
		return AgentConfig{}, err
	}

	if err := agentConfig.validate(); err != nil {
		return AgentConfig{}, err
	}

	return agentConfig, nil
}

func (agentConfig AgentConfig) validate() error {
	if agentConfig.PollInterval <= 0 {
		return fmt.Errorf("poll interval must be positive, got %s", agentConfig.PollInterval)
	}
	if agentConfig.ReportInterval <= 0 {
		return fmt.Errorf("report interval must be positive, got %s", agentConfig.ReportInterval)
	}
	if agentConfig.RateLimit < 1 {
		return fmt.Errorf("rate limit must be at least 1, got %d", agentConfig.RateLimit)
	}

	return nil
}
