// Package config carrega a configuração da aplicação a partir de variáveis de ambiente.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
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
	// CORSAllowedOrigins: origens de navegador liberadas (CORS e WebSocket), ex.: Expo Web.
	CORSAllowedOrigins []string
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
	if cfg.CORSAllowedOrigins, err = parseOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// parseOrigins lê uma lista separada por vírgulas, como "http://localhost:8081,https://app.exemplo.com".
// Cada item deve ser só esquema + host (+ porta), exatamente como o navegador envia no Origin.
// "*" não é aceito: liberar qualquer site não é necessário para o app.
func parseOrigins(raw string) ([]string, error) {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		u, err := url.Parse(item)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.ContainsAny(item, "*?[") {
			return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS: %q inválida; use esquema e host, ex.: http://localhost:8081", item)
		}
		out = append(out, strings.ToLower(u.Scheme+"://"+u.Host))
	}
	return out, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
