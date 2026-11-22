// Package server é a composition root: monta adapters, casos de uso e o handler HTTP.
// Usado pelo main e pelos testes de contrato, para que ambos testem a mesma montagem.
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"find-players/internal/adapters/dispatch"
	httpadapter "find-players/internal/adapters/http"
	"find-players/internal/adapters/mail"
	"find-players/internal/adapters/postgres"
	"find-players/internal/adapters/push"
	"find-players/internal/adapters/security"
	"find-players/internal/app"
	"find-players/internal/config"
	"find-players/internal/ports"
)

type Server struct {
	Handler   http.Handler
	Hub       *httpadapter.Hub
	publisher *dispatch.AsyncPublisher
}

func New(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) (*Server, error) {
	tokens, err := security.NewJWTIssuer(cfg.JWTSecret, cfg.JWTTTL)
	if err != nil {
		return nil, err
	}
	users := postgres.NewUserRepository(pool)
	events := postgres.NewEventRepository(pool)
	pushTokens := postgres.NewPushTokenRepository(pool)

	var sender ports.PushSender = push.NewExpoSender(cfg.ExpoPushURL, cfg.ExpoAccessToken)
	if cfg.PushDriver == "log" {
		sender = push.NewLogSender(logger)
	}

	var mailer ports.Mailer = mail.NewLogMailer(logger)
	if cfg.MailDriver == "smtp" {
		if mailer, err = mail.NewSMTPMailer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom); err != nil {
			return nil, err
		}
	}

	hasher := security.NewBcryptHasher(cfg.BcryptCost)
	authService, err := app.NewAuthService(users, hasher, tokens)
	if err != nil {
		return nil, err
	}

	// Mudanças de eventos são processadas em segundo plano por dois consumidores:
	// notificações push e o hub WebSocket (tempo real).
	hub := httpadapter.NewHub(authService, logger, cfg.CORSAllowedOrigins...)
	publisher := dispatch.NewAsyncPublisher(logger, 1024,
		app.NewPushNotifier(pushTokens, events, sender, cfg.Location),
		hub,
	)

	eventService := app.NewEventService(events, users, postgres.NewVenueRepository(pool), publisher, time.Now)

	handler := httpadapter.NewRouter(httpadapter.Deps{
		DB:   pool,
		Auth: authService,
		PasswordReset: app.NewPasswordResetService(users, postgres.NewPasswordResetRepository(pool),
			mailer, hasher, tokens, time.Now),
		Events:             eventService,
		Venues:             eventService,
		Push:               app.NewPushTokenService(pushTokens, sender),
		Account:            app.NewAccountService(users, hasher, tokens, eventService, time.Now),
		Hub:                hub,
		Logger:             logger,
		AuthAttemptLimit:   cfg.AuthAttemptLimit,
		TrustProxy:         cfg.TrustProxy,
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
	})

	return &Server{Handler: handler, Hub: hub, publisher: publisher}, nil
}

// Close processa as mudanças pendentes (push/WebSocket). Chamar após o servidor HTTP parar.
func (s *Server) Close() {
	s.publisher.Close()
}
