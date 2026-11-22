// Package config carrega a configuração da aplicação a partir de variáveis de ambiente.
package config

import (
	"fmt"
	"os"
	"strconv"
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

	// MailDriver: "smtp" envia de verdade; "log" só registra no log (dev/testes).
	MailDriver   string
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string

	// AuthAttemptLimit: tentativas que falharam (login, recuperação) por IP a cada 15 min; 0 desativa.
	AuthAttemptLimit int
	// TrustProxy: a API está atrás de um proxy reverso; o IP do cliente vem de X-Forwarded-For.
	TrustProxy bool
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

	cfg.MailDriver = getEnv("MAIL_DRIVER", "smtp")
	switch cfg.MailDriver {
	case "log":
	case "smtp":
		cfg.SMTPHost = os.Getenv("SMTP_HOST")
		cfg.SMTPUsername = os.Getenv("SMTP_USERNAME")
		cfg.SMTPPassword = os.Getenv("SMTP_PASSWORD")
		cfg.SMTPFrom = os.Getenv("SMTP_FROM")
		if cfg.SMTPHost == "" || cfg.SMTPFrom == "" {
			return Config{}, fmt.Errorf("com MAIL_DRIVER=smtp, SMTP_HOST e SMTP_FROM são obrigatórios (ou use MAIL_DRIVER=log em desenvolvimento)")
		}
		if cfg.SMTPPort, err = strconv.Atoi(getEnv("SMTP_PORT", "587")); err != nil || cfg.SMTPPort <= 0 || cfg.SMTPPort > 65535 {
			return Config{}, fmt.Errorf("SMTP_PORT inválido")
		}
	default:
		return Config{}, fmt.Errorf("MAIL_DRIVER deve ser 'smtp' ou 'log'")
	}

	if cfg.AuthAttemptLimit, err = strconv.Atoi(getEnv("AUTH_ATTEMPT_LIMIT", "20")); err != nil || cfg.AuthAttemptLimit < 0 {
		return Config{}, fmt.Errorf("AUTH_ATTEMPT_LIMIT deve ser um número >= 0 (0 desativa)")
	}
	if cfg.TrustProxy, err = strconv.ParseBool(getEnv("TRUST_PROXY", "false")); err != nil {
		return Config{}, fmt.Errorf("TRUST_PROXY deve ser true ou false")
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
