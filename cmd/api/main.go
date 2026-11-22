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

	"find-players/internal/adapters/postgres"
	"find-players/internal/config"
	"find-players/internal/server"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	// Padrão global também em JSON: chamadas a slog.* (ex.: erros 500 em respond.go) saem no mesmo formato.
	slog.SetDefault(logger)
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

	app, err := server.New(cfg, pool, logger)
	if err != nil {
		return err
	}
	defer app.Close() // roda depois do Shutdown do servidor: processa as mudanças pendentes
	logger.Info("configuração", "push_driver", cfg.PushDriver, "mail_driver", cfg.MailDriver,
		"auth_attempt_limit", cfg.AuthAttemptLimit, "trust_proxy", cfg.TrustProxy,
		"cors_allowed_origins", cfg.CORSAllowedOrigins)

	// Prazos contra clientes lentos ou conexões esquecidas abertas (o WebSocket remove os
	// seus no upgrade). WriteTimeout cobre o tempo total da resposta, incluindo o envio
	// de email na recuperação de senha (até 15 s).
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           app.Handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	// Shutdown não acompanha conexões WebSocket (hijacked): o hub as fecha explicitamente.
	srv.RegisterOnShutdown(app.Hub.Close)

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
