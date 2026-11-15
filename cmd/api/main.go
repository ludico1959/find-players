// Ponto de entrada da API: monta as dependências (composition root) e sobe o servidor HTTP.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // embute a base de fusos horários (imagem distroless não depende do sistema)

	"find-players/internal/adapters/dispatch"
	httpadapter "find-players/internal/adapters/http"
	"find-players/internal/adapters/postgres"
	"find-players/internal/adapters/push"
	"find-players/internal/adapters/security"
	"find-players/internal/app"
	"find-players/internal/config"
	"find-players/internal/ports"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Composition root: adapters concretos são injetados nos casos de uso via portas.
	tokens, err := security.NewJWTIssuer(cfg.JWTSecret, cfg.JWTTTL)
	if err != nil {
		return err
	}
	users := postgres.NewUserRepository(pool)
	events := postgres.NewEventRepository(pool)
	pushTokens := postgres.NewPushTokenRepository(pool)

	var sender ports.PushSender = push.NewExpoSender(cfg.ExpoPushURL, cfg.ExpoAccessToken)
	if cfg.PushDriver == "log" {
		sender = push.NewLogSender(logger)
	}
	logger.Info("push configurado", "driver", cfg.PushDriver)

	hasher := security.NewBcryptHasher(0)
	authService, err := app.NewAuthService(users, hasher, tokens)
	if err != nil {
		return err
	}

	// Mudanças de eventos são processadas em segundo plano por dois consumidores:
	// notificações push e o hub WebSocket (tempo real).
	hub := httpadapter.NewHub(authService, logger)
	publisher := dispatch.NewAsyncPublisher(logger, 1024,
		app.NewPushNotifier(pushTokens, events, sender, cfg.Location),
		hub,
	)
	defer publisher.Close() // roda depois do Shutdown do servidor: envia o que ficou na fila

	eventService := app.NewEventService(events, users, publisher, time.Now)

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpadapter.NewRouter(httpadapter.Deps{
			DB:      pool,
			Auth:    authService,
			Events:  eventService,
			Push:    app.NewPushTokenService(pushTokens),
			Account: app.NewAccountService(users, hasher, eventService),
			Hub:     hub,
			Logger:  logger,
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	// Shutdown não acompanha conexões WebSocket (hijacked): o hub as fecha explicitamente.
	srv.RegisterOnShutdown(hub.Close)

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
