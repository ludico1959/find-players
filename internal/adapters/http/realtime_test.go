package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"find-players/internal/domain"
)

type fakeAuth struct{}

func (fakeAuth) Authenticate(_ context.Context, token string) (string, error) {
	if id, ok := strings.CutPrefix(token, "ok-"); ok {
		return id, nil
	}
	return "", domain.ErrUnauthorized
}

const (
	evA = "aaaaaaaa-0000-0000-0000-000000000001"
	evB = "bbbbbbbb-0000-0000-0000-000000000002"
)

func newTestHub(t *testing.T) (*Hub, *httptest.Server) {
	t.Helper()
	hub := NewHub(fakeAuth{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	// Passa pelo middleware de log para garantir que o upgrade funciona através dele.
	srv := httptest.NewServer(logRequests(slog.New(slog.NewTextHandler(io.Discard, nil)), hub))
	t.Cleanup(func() { hub.Close(); srv.Close() })
	return hub, srv
}

func dial(t *testing.T, srv *httptest.Server, query string, header http.Header) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws" + query
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

func send(t *testing.T, c *websocket.Conn, v any) {
	t.Helper()
	b, _ := json.Marshal(v)
	if err := c.Write(context.Background(), websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
}

func recv(t *testing.T, c *websocket.Conn) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	return m
}

func change(eventID string, t domain.ChangeType) domain.EventChange {
	return domain.EventChange{
		Type:    t,
		ActorID: "u-actor",
		Event: domain.Event{
			ID: eventID, Category: domain.CategoryC, Gender: domain.EventLivre, MaxPlayers: 4,
			MaleCount: 1, FemaleCount: 2, Status: domain.EventOpen, ViewerRegistered: true,
		},
	}
}

func TestWS_RequiresValidToken(t *testing.T) {
	_, srv := newTestHub(t)
	for _, q := range []string{"", "?token=invalido"} {
		_, resp, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws"+q, nil)
		if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("query %q: esperava 401, veio %v %v", q, resp, err)
		}
	}
}

func TestWS_SubscribeAndReceiveOnlySubscribedEvents(t *testing.T) {
	hub, srv := newTestHub(t)
	c := dial(t, srv, "?token=ok-user1", nil)

	send(t, c, map[string]any{"type": "subscribe", "event_ids": []string{strings.ToUpper(evA)}})
	if ack := recv(t, c); ack["type"] != "subscribed" {
		t.Fatalf("esperava ack, veio %v", ack)
	}

	_ = hub.Handle(context.Background(), change(evB, domain.ChangePlayerJoined)) // não assinado
	_ = hub.Handle(context.Background(), change(evA, domain.ChangePlayerJoined))

	m := recv(t, c)
	ev, _ := m["event"].(map[string]any)
	if m["type"] != "event_changed" || m["change"] != "player_joined" || ev["id"] != evA {
		t.Fatalf("mensagem inesperada (deveria ser só do evento A): %v", m)
	}
	if ev["registered_count"] != float64(3) || ev["spots_left"] != float64(1) || m["actor_id"] != "u-actor" {
		t.Errorf("campos do evento: %v", m)
	}
	if _, ok := ev["is_registered"]; ok {
		t.Error("is_registered depende de quem consulta e não deveria ir no WebSocket")
	}

	// Depois de cancelar a assinatura, não recebe mais; ack confirma a ordem.
	send(t, c, map[string]any{"type": "unsubscribe", "event_ids": []string{evA}})
	recv(t, c)
	_ = hub.Handle(context.Background(), change(evA, domain.ChangePlayerLeft))
	send(t, c, map[string]any{"type": "subscribe", "event_ids": []string{evB}})
	if m := recv(t, c); m["type"] != "subscribed" {
		t.Fatalf("não deveria receber mudança de evento não assinado: %v", m)
	}
}

func TestWS_SubscribeAllAndHeaderAuth(t *testing.T) {
	hub, srv := newTestHub(t)
	c := dial(t, srv, "", http.Header{"Authorization": {"Bearer ok-user2"}})

	send(t, c, map[string]any{"type": "subscribe", "all": true})
	if ack := recv(t, c); ack["all"] != true {
		t.Fatalf("ack: %v", ack)
	}
	_ = hub.Handle(context.Background(), change(evB, domain.ChangeEventCreated))
	if m := recv(t, c); m["change"] != "event_created" {
		t.Fatalf("esperava event_created, veio %v", m)
	}
}

func TestWS_InvalidMessages(t *testing.T) {
	_, srv := newTestHub(t)
	c := dial(t, srv, "?token=ok-user3", nil)

	for _, msg := range []string{
		`não é json`,
		`{"type":"dance"}`,
		`{"type":"subscribe","event_ids":["abc"]}`,
	} {
		_ = c.Write(context.Background(), websocket.MessageText, []byte(msg))
		if m := recv(t, c); m["type"] != "error" {
			t.Errorf("mensagem %q: esperava erro, veio %v", msg, m)
		}
	}
}

func TestWS_HubCloseDisconnectsClients(t *testing.T) {
	hub, srv := newTestHub(t)
	c := dial(t, srv, "?token=ok-user4", nil)
	send(t, c, map[string]any{"type": "subscribe", "all": true})
	recv(t, c)
	if hub.Count() != 1 {
		t.Fatalf("esperava 1 conexão, há %d", hub.Count())
	}

	// Como no desligamento real: o hub fecha enquanto o app está lendo. O hub espera o app
	// confirmar o fechamento (handshake), então Close roda em paralelo à leitura.
	closed := make(chan struct{})
	go func() {
		hub.Close()
		close(closed)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _, err := c.Read(ctx)
	var ce websocket.CloseError
	if !errors.As(err, &ce) || ce.Code != websocket.StatusGoingAway {
		t.Fatalf("esperava fechamento GoingAway, veio %v", err)
	}
	select {
	case <-closed:
	case <-ctx.Done():
		t.Fatal("hub.Close não terminou após o app confirmar o fechamento")
	}

	// Conexões novas após o fechamento são recusadas.
	c2 := dial(t, srv, "?token=ok-user5", nil)
	if _, _, err := c2.Read(ctx); err == nil {
		t.Error("conexão após Close deveria ser encerrada")
	}
}
