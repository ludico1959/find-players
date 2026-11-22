package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAttemptLimiter_CountsOnlyFailures(t *testing.T) {
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	l := newAttemptLimiter(3, false, func() time.Time { return now })
	status := http.StatusUnauthorized
	h := l.wrap("login", failedLogin, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	do := func(ip string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
		r.RemoteAddr = ip + ":5555"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	// Acertos não gastam tentativas.
	status = http.StatusOK
	for i := 0; i < 10; i++ {
		if w := do("10.0.0.1"); w.Code != http.StatusOK {
			t.Fatalf("login certo nº %d bloqueado: %d", i+1, w.Code)
		}
	}
	// 3 erros passam; o 4º é bloqueado com Retry-After.
	status = http.StatusUnauthorized
	for i := 0; i < 3; i++ {
		if w := do("10.0.0.1"); w.Code != http.StatusUnauthorized {
			t.Fatalf("erro nº %d deveria chegar ao handler: %d", i+1, w.Code)
		}
	}
	w := do("10.0.0.1")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("4º erro: esperava 429 com Retry-After, veio %d %q", w.Code, w.Header().Get("Retry-After"))
	}
	// Bloqueado, nem a senha certa entra; outro IP não é afetado.
	status = http.StatusOK
	if w := do("10.0.0.1"); w.Code != http.StatusTooManyRequests {
		t.Errorf("IP bloqueado deveria continuar bloqueado: %d", w.Code)
	}
	if w := do("10.0.0.2"); w.Code != http.StatusOK {
		t.Errorf("outro IP não deveria ser bloqueado: %d", w.Code)
	}
	// As fichas voltam com o tempo: 3 por 15 min = 1 a cada 5 min.
	now = now.Add(5 * time.Minute)
	if w := do("10.0.0.1"); w.Code != http.StatusOK {
		t.Errorf("depois de 5 min deveria liberar uma tentativa: %d", w.Code)
	}
}

func TestAttemptLimiter_DisabledAndProxy(t *testing.T) {
	if newAttemptLimiter(0, false, time.Now) != nil {
		t.Error("limite 0 deve desativar")
	}
	var disabled *attemptLimiter
	next := http.NotFoundHandler()
	if disabled.wrap("x", everyAttempt, next) == nil {
		t.Error("limitador desativado deve devolver o handler original")
	}

	l := newAttemptLimiter(1, true, time.Now)
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.RemoteAddr = "172.18.0.5:1234" // o proxy
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	if ip := l.clientIP(r); ip != "203.0.113.9" {
		t.Errorf("deveria usar o último IP (o que o proxy viu), veio %s", ip)
	}
	l.trustProxy = false
	if ip := l.clientIP(r); ip != "172.18.0.5" {
		t.Errorf("sem TRUST_PROXY o cabeçalho é ignorado (pode ser forjado), veio %s", ip)
	}
}
