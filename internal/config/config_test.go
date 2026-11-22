package config

import (
	"strings"
	"testing"
	"time"
)

// setBase define o mínimo para Load funcionar e limpa as demais variáveis.
func setBase(t *testing.T) {
	t.Helper()
	for _, k := range []string{"HTTP_ADDR", "JWT_TTL", "PUSH_DRIVER", "EXPO_PUSH_URL", "EXPO_ACCESS_TOKEN", "APP_TIMEZONE",
		"MAIL_DRIVER", "SMTP_HOST", "SMTP_PORT", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_FROM", "AUTH_ATTEMPT_LIMIT", "TRUST_PROXY"} {
		t.Setenv(k, "")
	}
	t.Setenv("DATABASE_URL", "postgres://u:p@db/x")
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("MAIL_DRIVER", "log")
}

func TestLoad_Defaults(t *testing.T) {
	setBase(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case cfg.HTTPAddr != ":8080":
		t.Errorf("HTTPAddr: %q", cfg.HTTPAddr)
	case cfg.JWTTTL != 168*time.Hour:
		t.Errorf("JWTTTL: %v", cfg.JWTTTL)
	case cfg.PushDriver != "expo":
		t.Errorf("PushDriver: %q", cfg.PushDriver)
	case cfg.Location.String() != "America/Sao_Paulo":
		t.Errorf("Location: %v", cfg.Location)
	case cfg.AuthAttemptLimit != 20 || cfg.TrustProxy:
		t.Errorf("limite/proxy: %d %v", cfg.AuthAttemptLimit, cfg.TrustProxy)
	case cfg.CORSAllowedOrigins != nil:
		t.Errorf("CORS deve vir desativado: %v", cfg.CORSAllowedOrigins)
	case cfg.ShutdownTimeout != 10*time.Second:
		t.Errorf("ShutdownTimeout: %v", cfg.ShutdownTimeout)
	}
}

func TestLoad_MailDefaultsToSMTPAndRequiresServer(t *testing.T) {
	setBase(t)
	t.Setenv("MAIL_DRIVER", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "SMTP_HOST") {
		t.Fatalf("sem MAIL_DRIVER, o padrão é smtp e exige servidor; veio %v", err)
	}
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_FROM", "Find Players <nao-responda@example.com>")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MailDriver != "smtp" || cfg.SMTPPort != 587 {
		t.Errorf("driver/porta: %q %d", cfg.MailDriver, cfg.SMTPPort)
	}
}

func TestLoad_Overrides(t *testing.T) {
	setBase(t)
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("JWT_TTL", "24h")
	t.Setenv("PUSH_DRIVER", "log")
	t.Setenv("APP_TIMEZONE", "UTC")
	t.Setenv("AUTH_ATTEMPT_LIMIT", "0")
	t.Setenv("TRUST_PROXY", "true")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":9090" || cfg.JWTTTL != 24*time.Hour || cfg.PushDriver != "log" ||
		cfg.Location != time.UTC || cfg.AuthAttemptLimit != 0 || !cfg.TrustProxy {
		t.Errorf("valores não aplicados: %+v", cfg)
	}
}

func TestLoad_CORSOrigins(t *testing.T) {
	setBase(t)
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://localhost:8081, HTTPS://App.Exemplo.com ,")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cfg.CORSAllowedOrigins, " ") != "http://localhost:8081 https://app.exemplo.com" {
		t.Errorf("origens: %v", cfg.CORSAllowedOrigins)
	}
	for _, bad := range []string{"*", "localhost:8081", "http://localhost:8081/", "ftp://x.com", "http://*.exemplo.com", "http://u@x.com"} {
		t.Setenv("CORS_ALLOWED_ORIGINS", bad)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
			t.Errorf("%q deveria ser recusada: %v", bad, err)
		}
	}
}

func TestLoad_Invalid(t *testing.T) {
	tests := []struct {
		key, value, wantErr string
	}{
		{"DATABASE_URL", "", "DATABASE_URL"},
		{"JWT_SECRET", "", "JWT_SECRET"},
		{"JWT_TTL", "sete dias", "JWT_TTL"},
		{"JWT_TTL", "-1h", "JWT_TTL"},
		{"PUSH_DRIVER", "fcm", "PUSH_DRIVER"},
		{"APP_TIMEZONE", "Marte/Olympus", "APP_TIMEZONE"},
		{"MAIL_DRIVER", "carta", "MAIL_DRIVER"},
		{"AUTH_ATTEMPT_LIMIT", "-1", "AUTH_ATTEMPT_LIMIT"},
		{"AUTH_ATTEMPT_LIMIT", "muitas", "AUTH_ATTEMPT_LIMIT"},
		{"TRUST_PROXY", "talvez", "TRUST_PROXY"},
	}
	for _, tt := range tests {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			setBase(t)
			t.Setenv(tt.key, tt.value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("esperava erro mencionando %s, veio %v", tt.wantErr, err)
			}
		})
	}
}

func TestLoad_InvalidSMTPPort(t *testing.T) {
	setBase(t)
	t.Setenv("MAIL_DRIVER", "smtp")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_FROM", "a@example.com")
	for _, p := range []string{"abc", "0", "70000"} {
		t.Setenv("SMTP_PORT", p)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "SMTP_PORT") {
			t.Errorf("SMTP_PORT=%s deveria falhar, veio %v", p, err)
		}
	}
}
