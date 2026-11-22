package mail

import (
	"context"
	"log/slog"

	"find-players/internal/domain"
)

// LogMailer só registra o email no log, sem enviar. Para desenvolvimento e testes:
// o código de recuperação aparece em "docker compose logs api".
type LogMailer struct {
	logger *slog.Logger
}

func NewLogMailer(logger *slog.Logger) *LogMailer { return &LogMailer{logger: logger} }

func (m *LogMailer) Send(_ context.Context, msg domain.Email) error {
	m.logger.Info("email (MAIL_DRIVER=log, não enviado)", "to", msg.To, "subject", msg.Subject, "body", msg.Body)
	return nil
}
