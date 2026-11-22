package http

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// attemptLimiter limita, por IP, as tentativas que FALHARAM em rotas sensíveis (senha
// errada, código de recuperação errado). Quem acerta não gasta tentativas, então o uso
// normal não é afetado, mas adivinhar senhas fica lento demais para valer a pena.
//
// Funciona como um balde de fichas: cada IP começa com "max" fichas; cada falha gasta
// uma, e as fichas voltam aos poucos (max a cada "window"). Sem fichas, a resposta é 429.
// O estado fica em memória: com mais de uma instância da API, cada uma conta o seu.
type attemptLimiter struct {
	mu         sync.Mutex
	max        float64
	perSecond  float64
	buckets    map[string]*bucket
	trustProxy bool
	now        func() time.Time
	lastSweep  time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

const limiterWindow = 15 * time.Minute

func newAttemptLimiter(max int, trustProxy bool, now func() time.Time) *attemptLimiter {
	if max <= 0 {
		return nil // desativado
	}
	return &attemptLimiter{
		max: float64(max), perSecond: float64(max) / limiterWindow.Seconds(),
		buckets: map[string]*bucket{}, trustProxy: trustProxy, now: now,
	}
}

// take reserva uma ficha para a chave. Retorna false e o tempo de espera se não houver.
func (l *attemptLimiter) take(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.max, last: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.max, b.tokens+now.Sub(b.last).Seconds()*l.perSecond)
	b.last = now
	if b.tokens < 1 {
		wait := time.Duration((1 - b.tokens) / l.perSecond * float64(time.Second))
		return false, wait
	}
	b.tokens--
	return true, 0
}

// refund devolve a ficha de uma tentativa que deu certo.
func (l *attemptLimiter) refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b, ok := l.buckets[key]; ok {
		b.tokens = math.Min(l.max, b.tokens+1)
	}
}

// sweep remove, a cada minuto, os baldes já cheios (IPs que pararam de errar).
func (l *attemptLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < time.Minute {
		return
	}
	l.lastSweep = now
	for k, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.perSecond >= l.max {
			delete(l.buckets, k)
		}
	}
}

// wrap aplica o limite à rota. failed diz, pelo status da resposta, se a tentativa falhou.
func (l *attemptLimiter) wrap(name string, failed func(status int) bool, next http.Handler) http.Handler {
	if l == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := name + "|" + l.clientIP(r)
		ok, wait := l.take(key)
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
			writeErrorBody(w, http.StatusTooManyRequests, "too_many_attempts",
				"muitas tentativas; aguarde alguns minutos e tente de novo", nil)
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if !failed(rec.status) {
			l.refund(key)
		}
	})
}

// clientIP usa o endereço da conexão. Atrás de um proxy reverso (Caddy, Nginx), todas as
// conexões vêm do proxy: com TRUST_PROXY=true usamos o último IP de X-Forwarded-For, que é
// o que o proxy viu (os anteriores podem ter sido forjados pelo cliente).
func (l *attemptLimiter) clientIP(r *http.Request) string {
	if l.trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
