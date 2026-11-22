package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

// Protocolo WebSocket (GET /ws):
//
// Autenticação: header "Authorization: Bearer <jwt>" ou ?token=<jwt>.
//
// Cliente → servidor:
//   {"type": "subscribe",   "event_ids": ["..."]}   acompanha eventos específicos
//   {"type": "subscribe",   "all": true}             acompanha todos (tela do calendário)
//   {"type": "unsubscribe", "event_ids": ["..."]}
//   {"type": "unsubscribe", "all": true}
//
// Servidor → cliente:
//   {"type": "subscribed", "event_ids": [...], "all": false}
//   {"type": "event_changed", "change": "player_joined", "actor_id": "...", "target_id": "...", "event": {...}}
//   {"type": "error", "message": "..."}
//
// "event" tem o mesmo formato da API REST, sem os campos que dependem de quem consulta
// (is_registered, is_waitlisted): o app compara actor_id/target_id com o próprio ID.

const (
	wsSendBuffer      = 32               // mensagens pendentes por cliente antes de desconectá-lo
	wsWriteTimeout    = 10 * time.Second // tempo máximo para escrever uma mensagem
	wsPingInterval    = 30 * time.Second
	wsReadLimit       = 16 << 10 // 16 KiB por mensagem recebida
	wsMaxSubscription = 500      // eventos acompanhados por conexão
)

// Hub mantém as conexões WebSocket e repassa as mudanças de eventos a quem as acompanha.
// É ao mesmo tempo adaptador de entrada (conexões dos clientes) e de saída (ports.ChangeHandler).
type Hub struct {
	auth           ports.Authenticator
	logger         *slog.Logger
	allowedOrigins []string

	mu      sync.RWMutex
	clients map[*wsClient]struct{}
	closed  bool
}

// allowedOrigins: origens de navegador aceitas além da própria API (as mesmas do CORS).
// O app nativo não envia Origin e é sempre aceito.
func NewHub(auth ports.Authenticator, logger *slog.Logger, allowedOrigins ...string) *Hub {
	return &Hub{auth: auth, logger: logger, allowedOrigins: allowedOrigins, clients: map[*wsClient]struct{}{}}
}

type wsClient struct {
	conn   *websocket.Conn
	userID string
	send   chan []byte
	done   chan struct{}
	once   sync.Once

	mu   sync.RWMutex
	subs map[string]struct{}
	all  bool
}

func (c *wsClient) wants(eventID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.all {
		return true
	}
	_, ok := c.subs[eventID]
	return ok
}

// close encerra a conexão uma única vez.
//
// A ordem importa: primeiro envia o quadro de fechamento (com o código e o motivo) e faz o
// handshake com o app; só depois sinaliza done, que cancela o contexto da leitura. Cancelar
// antes faria a biblioteca derrubar a conexão na hora, e o app veria um EOF em vez do motivo.
func (c *wsClient) close(code websocket.StatusCode, reason string) {
	c.once.Do(func() {
		_ = c.conn.Close(code, reason)
		close(c.done)
	})
}

// Handle recebe uma mudança (via AsyncPublisher) e envia a quem a acompanha.
func (h *Hub) Handle(_ context.Context, c domain.EventChange) error {
	ev := toEventResponse(c.Event)
	ev.IsRegistered, ev.IsWaitlisted = nil, nil // dependem de quem consulta
	msg, err := json.Marshal(map[string]any{
		"type":      "event_changed",
		"change":    c.Type,
		"actor_id":  c.ActorID,
		"target_id": c.TargetID,
		"event":     ev,
	})
	if err != nil {
		return err
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	for cl := range h.clients {
		if !cl.wants(c.Event.ID) {
			continue
		}
		select {
		case cl.send <- msg:
		default:
			// Cliente lento: desconecta em vez de travar os demais. O app reconecta e recarrega.
			go cl.close(websocket.StatusPolicyViolation, "cliente lento")
		}
	}
	return nil
}

// Count retorna o número de conexões abertas.
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// Close desconecta todos os clientes (chamado no desligamento do servidor).
func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	clients := make([]*wsClient, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	h.mu.Unlock()
	// Em paralelo: cada fechamento espera a resposta do app (até 5 s na biblioteca).
	var wg sync.WaitGroup
	for _, c := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.close(websocket.StatusGoingAway, "servidor reiniciando")
		}()
	}
	wg.Wait()
}

func (h *Hub) add(c *wsClient) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return false
	}
	h.clients[c] = struct{}{}
	return true
}

func (h *Hub) remove(c *wsClient) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
}

func wsToken(r *http.Request) string {
	if scheme, tok, ok := strings.Cut(r.Header.Get("Authorization"), " "); ok && strings.EqualFold(scheme, "Bearer") {
		return tok
	}
	return r.URL.Query().Get("token")
}

// ServeHTTP autentica, faz o upgrade para WebSocket e mantém a conexão.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token := wsToken(r)
	if token == "" {
		writeError(w, r, domain.ErrUnauthorized)
		return
	}
	userID, err := h.auth.Authenticate(r.Context(), token)
	if err != nil {
		writeError(w, r, err)
		return
	}

	// O http.Server tem ReadTimeout/WriteTimeout para requisições comuns; uma conexão
	// WebSocket dura horas, então removemos esses prazos antes do upgrade. A conexão
	// continua protegida pelo ping periódico do hub.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	// Sem OriginPatterns, o pacote recusa navegadores de outra origem (proteção contra sites
	// alheios abrindo conexões); as origens configuradas são comparadas por inteiro.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.allowedOrigins})
	if err != nil {
		return // Accept já respondeu com o erro
	}
	conn.SetReadLimit(wsReadLimit)

	c := &wsClient{
		conn: conn, userID: userID,
		send: make(chan []byte, wsSendBuffer), done: make(chan struct{}),
		subs: map[string]struct{}{},
	}
	if !h.add(c) {
		c.close(websocket.StatusGoingAway, "servidor reiniciando")
		return
	}
	defer h.remove(c)
	h.logger.Info("ws conectado", "user_id", userID, "conexoes", h.Count())

	// Contexto independente da requisição: a conexão vive até o cliente sair ou o hub fechar.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-c.done
		cancel()
	}()

	go h.writeLoop(ctx, c)
	h.readLoop(ctx, c)
	c.close(websocket.StatusNormalClosure, "")
	h.logger.Info("ws desconectado", "user_id", userID)
}

type wsClientMessage struct {
	Type     string   `json:"type"`
	EventIDs []string `json:"event_ids"`
	All      bool     `json:"all"`
}

func (h *Hub) readLoop(ctx context.Context, c *wsClient) {
	for {
		_, data, err := c.conn.Read(ctx)
		if err != nil {
			return
		}
		var m wsClientMessage
		if err := json.Unmarshal(data, &m); err != nil {
			c.reply(map[string]any{"type": "error", "message": "JSON inválido"})
			continue
		}
		if err := c.apply(m); err != nil {
			c.reply(map[string]any{"type": "error", "message": err.Error()})
			continue
		}
		c.mu.RLock()
		ids := make([]string, 0, len(c.subs))
		for id := range c.subs {
			ids = append(ids, id)
		}
		all := c.all
		c.mu.RUnlock()
		c.reply(map[string]any{"type": "subscribed", "event_ids": ids, "all": all})
	}
}

func (c *wsClient) apply(m wsClientMessage) error {
	for _, id := range m.EventIDs {
		if !isUUID(id) {
			return errors.New("event_id inválido: " + id)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch m.Type {
	case "subscribe":
		if len(c.subs)+len(m.EventIDs) > wsMaxSubscription {
			return errors.New("limite de 500 eventos por conexão")
		}
		for _, id := range m.EventIDs {
			c.subs[strings.ToLower(id)] = struct{}{}
		}
		c.all = c.all || m.All
	case "unsubscribe":
		for _, id := range m.EventIDs {
			delete(c.subs, strings.ToLower(id))
		}
		if m.All {
			c.all = false
		}
	default:
		return errors.New("type deve ser subscribe ou unsubscribe")
	}
	return nil
}

// reply enfileira uma resposta para o cliente sem bloquear o loop de leitura.
func (c *wsClient) reply(v any) {
	b, _ := json.Marshal(v)
	select {
	case c.send <- b:
	default:
		go c.close(websocket.StatusPolicyViolation, "cliente lento")
	}
}

func (h *Hub) writeLoop(ctx context.Context, c *wsClient) {
	ping := time.NewTicker(wsPingInterval)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, wsWriteTimeout)
			err := c.conn.Write(wctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				c.close(websocket.StatusInternalError, "falha ao enviar")
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, wsWriteTimeout)
			err := c.conn.Ping(pctx)
			cancel()
			if err != nil {
				c.close(websocket.StatusPolicyViolation, "sem resposta ao ping")
				return
			}
		}
	}
}
