package push

import (
	"context"
	"log/slog"

	"find-players/internal/domain"
)

// LogSender não envia nada: só registra as notificações no log.
// Útil em desenvolvimento, testes e demonstrações (PUSH_DRIVER=log).
type LogSender struct {
	logger *slog.Logger
}

func NewLogSender(logger *slog.Logger) *LogSender {
	return &LogSender{logger: logger}
}

func (s *LogSender) Send(ctx context.Context, msgs []domain.PushMessage) ([]string, error) {
	for _, m := range msgs {
		s.logger.InfoContext(ctx, "push (log)", "to", m.To, "title", m.Title, "body", m.Body, "data", m.Data)
	}
	return nil, nil
}
