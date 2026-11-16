// Package http contém o adapter de entrada HTTP (handlers, rotas e middlewares).
package http

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"find-players/internal/ports"
)

// Pinger é a dependência mínima usada pelo health check.
type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	DB      Pinger
	Auth    ports.AuthUseCases
	Events  ports.EventUseCases
	Push    ports.PushTokenUseCases
	Account ports.AccountUseCases
	Hub     *Hub
	Logger  *slog.Logger
}

// route é uma rota da API. A tabela abaixo é a fonte única das rotas: o teste
// TestRoutesMatchOpenAPI garante que ela e api/openapi.yaml estejam sincronizadas.
type route struct {
	pattern      string // "MÉTODO /caminho"
	handler      http.Handler
	public       bool // sem autenticação
	undocumented bool // fora da especificação OpenAPI (a própria documentação)
}

func (d Deps) routes() []route {
	auth := authHandlers{auth: d.Auth}
	ev := eventHandlers{events: d.Events}
	push := pushHandlers{tokens: d.Push}
	acc := accountHandlers{accounts: d.Account}
	h := func(f http.HandlerFunc) http.Handler { return f }

	return []route{
		{pattern: "GET /health", handler: healthHandler(d.DB), public: true},
		{pattern: "GET /docs", handler: h(docsUI), public: true, undocumented: true},
		{pattern: "GET /openapi.yaml", handler: h(openAPISpec), public: true, undocumented: true},

		{pattern: "POST /auth/register", handler: h(auth.register), public: true},
		{pattern: "POST /auth/login", handler: h(auth.login), public: true},

		{pattern: "GET /me", handler: h(auth.me)},
		{pattern: "PATCH /me", handler: h(acc.updateProfile)},
		{pattern: "DELETE /me", handler: h(acc.deleteAccount)},
		{pattern: "PUT /me/password", handler: h(acc.changePassword)},
		{pattern: "GET /me/events", handler: h(ev.myEvents)},
		{pattern: "PUT /me/push-tokens", handler: h(push.register)},
		{pattern: "DELETE /me/push-tokens", handler: h(push.unregister)},

		{pattern: "GET /events", handler: h(ev.list)},
		{pattern: "POST /events", handler: h(ev.create)},
		{pattern: "GET /events/{id}", handler: h(ev.get)},
		{pattern: "PUT /events/{id}", handler: h(ev.update)},
		{pattern: "DELETE /events/{id}", handler: h(ev.cancel)},
		{pattern: "POST /events/{id}/registrations", handler: h(ev.join)},
		{pattern: "DELETE /events/{id}/registrations/me", handler: h(ev.leave)},
		{pattern: "DELETE /events/{id}/registrations/{userId}", handler: h(ev.removePlayer)},
		{pattern: "POST /events/{id}/waitlist", handler: h(ev.joinWaitlist)},
		{pattern: "DELETE /events/{id}/waitlist/me", handler: h(ev.leaveWaitlist)},

		// O hub autentica por conta própria (aceita também ?token=).
		{pattern: "GET /ws", handler: d.Hub, public: true},
	}
}

func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()
	for _, rt := range d.routes() {
		handler := rt.handler
		if !rt.public {
			handler = requireAuth(d.Auth, rt.handler.ServeHTTP)
		}
		mux.Handle(rt.pattern, handler)
	}
	return logRequests(d.Logger, mux)
}

func healthHandler(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy", "database": "down"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "up"})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap e Hijack permitem o upgrade para WebSocket através do middleware de log.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijack não suportado")
	}
	r.status = http.StatusSwitchingProtocols
	return hj.Hijack()
}

func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start),
		)
	})
}
