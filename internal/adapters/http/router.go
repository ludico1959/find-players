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

	"find-players/internal/app"
)

// Pinger é a dependência mínima usada pelo health check.
type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	DB      Pinger
	Auth    *app.AuthService
	Events  *app.EventService
	Push    *app.PushTokenService
	Account *app.AccountService
	Hub     *Hub
	Logger  *slog.Logger
}

func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler(d.DB))

	auth := authHandlers{auth: d.Auth}
	mux.HandleFunc("POST /auth/register", auth.register)
	mux.HandleFunc("POST /auth/login", auth.login)
	mux.HandleFunc("GET /me", requireAuth(d.Auth, auth.me))

	ev := eventHandlers{events: d.Events}
	protected := func(pattern string, h http.HandlerFunc) { mux.HandleFunc(pattern, requireAuth(d.Auth, h)) }
	protected("GET /events", ev.list)
	protected("POST /events", ev.create)
	protected("GET /events/{id}", ev.get)
	protected("PUT /events/{id}", ev.update)
	protected("DELETE /events/{id}", ev.cancel)
	protected("POST /events/{id}/registrations", ev.join)
	protected("DELETE /events/{id}/registrations/me", ev.leave)
	protected("DELETE /events/{id}/registrations/{userId}", ev.removePlayer)
	protected("POST /events/{id}/waitlist", ev.joinWaitlist)
	protected("DELETE /events/{id}/waitlist/me", ev.leaveWaitlist)
	protected("GET /me/events", ev.myEvents)

	push := pushHandlers{tokens: d.Push}
	protected("PUT /me/push-tokens", push.register)
	protected("DELETE /me/push-tokens", push.unregister)

	acc := accountHandlers{accounts: d.Account}
	protected("PATCH /me", acc.updateProfile)
	protected("PUT /me/password", acc.changePassword)
	protected("DELETE /me", acc.deleteAccount)

	mux.Handle("GET /ws", d.Hub)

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
