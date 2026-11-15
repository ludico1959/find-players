// Package dispatch entrega as mudanças de eventos aos consumidores (push, WebSocket, ...)
// fora do ciclo da requisição HTTP.
package dispatch

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

// AsyncPublisher implementa ports.ChangePublisher com uma fila em memória e um worker.
// Publish nunca bloqueia: se a fila estiver cheia, a mudança é descartada e logada,
// para que lentidão no envio de push nunca atrase a resposta da API.
type AsyncPublisher struct {
	queue    chan domain.EventChange
	handlers []ports.ChangeHandler
	logger   *slog.Logger
	timeout  time.Duration
	wg       sync.WaitGroup
	once     sync.Once
}

func NewAsyncPublisher(logger *slog.Logger, bufferSize int, handlers ...ports.ChangeHandler) *AsyncPublisher {
	p := &AsyncPublisher{
		queue:    make(chan domain.EventChange, bufferSize),
		handlers: handlers,
		logger:   logger,
		timeout:  30 * time.Second,
	}
	p.wg.Add(1)
	go p.run()
	return p
}

func (p *AsyncPublisher) Publish(_ context.Context, c domain.EventChange) {
	select {
	case p.queue <- c:
	default:
		p.logger.Warn("fila de mudanças cheia; mudança descartada", "type", c.Type, "event_id", c.Event.ID)
	}
}

func (p *AsyncPublisher) run() {
	defer p.wg.Done()
	for c := range p.queue {
		for _, h := range p.handlers {
			p.handle(h, c)
		}
	}
}

func (p *AsyncPublisher) handle(h ports.ChangeHandler, c domain.EventChange) {
	// Contexto próprio: o da requisição HTTP já terminou quando a mudança é processada.
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			p.logger.Error("pânico ao processar mudança", "panic", r, "type", c.Type)
		}
	}()
	if err := h.Handle(ctx, c); err != nil {
		p.logger.Error("falha ao processar mudança", "error", err, "type", c.Type, "event_id", c.Event.ID)
	}
}

// Close para de aceitar mudanças e espera as pendentes serem processadas.
// Deve ser chamado depois que o servidor HTTP parar de receber requisições.
func (p *AsyncPublisher) Close() {
	p.once.Do(func() { close(p.queue) })
	p.wg.Wait()
}
