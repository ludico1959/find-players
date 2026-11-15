package dispatch

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"

	"find-players/internal/domain"
)

type countingHandler struct {
	mu    sync.Mutex
	n     int
	err   error
	panic bool
}

func (h *countingHandler) Handle(context.Context, domain.EventChange) error {
	h.mu.Lock()
	h.n++
	h.mu.Unlock()
	if h.panic {
		panic("boom")
	}
	return h.err
}

func TestAsyncPublisher_DeliversToAllHandlersAndDrainsOnClose(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	failing := &countingHandler{err: errors.New("falhou")}
	panicking := &countingHandler{panic: true}
	ok := &countingHandler{}

	p := NewAsyncPublisher(logger, 100, failing, panicking, ok)
	for range 50 {
		p.Publish(context.Background(), domain.EventChange{Type: domain.ChangePlayerJoined})
	}
	p.Close()

	// Erro ou pânico em um handler não impede os outros nem as próximas mudanças.
	for name, h := range map[string]*countingHandler{"failing": failing, "panicking": panicking, "ok": ok} {
		if h.n != 50 {
			t.Errorf("%s recebeu %d mudanças, esperava 50", name, h.n)
		}
	}
	p.Close() // fechar duas vezes não deve travar nem dar pânico
}
