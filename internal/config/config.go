// Package config carrega a configuração da aplicação a partir de variáveis de ambiente.
package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	JWTSecret       string
	JWTTTL          time.Duration
	ShutdownTimeout time.Duration

	// PushDriver: "expo" envia de verdade; "log" só registra no log (dev/testes).
	PushDriver      string
	ExpoPushURL     string
	ExpoAccessToken string
	// Location é o fuso usado para exibir datas nas notificações.
	Location *time.Location
	// BcryptCost: 0 = padrão do bcrypt (10). Testes usam o mínimo para rodar rápido.
	BcryptCost int
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:        getEnv("HTTP_ADDR", ":8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		JWTSecret:       os.Getenv("JWT_SECRET"),
		ShutdownTimeout: 10 * time.Second,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("variável de ambiente DATABASE_URL é obrigatória")
	}
	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("variável de ambiente JWT_SECRET é obrigatória")
	}

	ttl, err := time.ParseDuration(getEnv("JWT_TTL", "168h"))
	if err != nil || ttl <= 0 {
		return Config{}, fmt.Errorf("JWT_TTL inválido (ex.: 24h, 168h)")
	}
	cfg.JWTTTL = ttl

	cfg.PushDriver = getEnv("PUSH_DRIVER", "expo")
	if cfg.PushDriver != "expo" && cfg.PushDriver != "log" {
		return Config{}, fmt.Errorf("PUSH_DRIVER deve ser 'expo' ou 'log'")
	}
	cfg.ExpoPushURL = os.Getenv("EXPO_PUSH_URL")
	cfg.ExpoAccessToken = os.Getenv("EXPO_ACCESS_TOKEN")

	tz := getEnv("APP_TIMEZONE", "America/Sao_Paulo")
	if cfg.Location, err = time.LoadLocation(tz); err != nil {
		return Config{}, fmt.Errorf("APP_TIMEZONE inválido: %w", err)
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
