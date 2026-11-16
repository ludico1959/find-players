package http

// Testes do adaptador HTTP isolado da aplicação: como ele depende só das portas de
// entrada (ports.*UseCases), os casos de uso são substituídos por dublês. Verificam a
// tradução HTTP ↔ casos de uso (autenticação, parâmetros, corpo, status e erros).

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

type stubAuth struct{ ports.AuthUseCases } // métodos não sobrescritos não são usados

func (stubAuth) Authenticate(_ context.Context, token string) (string, error) {
	if token == "tok-ana" {
		return "u-ana", nil
	}
	return "", domain.ErrUnauthorized
}

type stubEvents struct {
	ports.EventUseCases
	joinErr  error
	gotEvent string
	gotUser  string
	cancel   *string
}

func (s *stubEvents) Join(_ context.Context, eventID, userID string) (domain.Event, error) {
	s.gotEvent, s.gotUser = eventID, userID
	if s.joinErr != nil {
		return domain.Event{}, s.joinErr
	}
	return domain.Event{ID: eventID, Category: domain.CategoryC, Gender: domain.EventLivre, MaxPlayers: 4,
		FemaleCount: 1, Status: domain.EventOpen, ViewerRegistered: true, StartsAt: time.Now().Add(time.Hour)}, nil
}

func (s *stubEvents) Cancel(_ context.Context, _, _ string, reason *string) error {
	s.cancel = reason
	return nil
}

const evID = "11111111-2222-3333-4444-555555555555"

func newTestRouter(events *stubEvents) http.Handler {
	return NewRouter(Deps{Auth: stubAuth{}, Events: events, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
}

func do(h http.Handler, method, path, token, body string) (*httptest.ResponseRecorder, map[string]any) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec, m
}

func TestHandler_JoinPassesUserFromToken(t *testing.T) {
	ev := &stubEvents{}
	rec, body := do(newTestRouter(ev), "POST", "/events/"+evID+"/registrations", "tok-ana", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %v", rec.Code, body)
	}
	if ev.gotEvent != evID || ev.gotUser != "u-ana" {
		t.Errorf("caso de uso recebeu evento=%q usuário=%q", ev.gotEvent, ev.gotUser)
	}
	if body["is_registered"] != true || body["spots_left"] != float64(3) {
		t.Errorf("resposta: %v", body)
	}
}

func TestHandler_DomainErrorsBecomeHTTPStatus(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrEventFull, 409, "event_full"},
		{domain.ErrLeaveDeadline, 409, "leave_deadline_passed"},
		{domain.ErrNotFound, 404, "not_found"},
		{domain.ErrForbidden, 403, "forbidden"},
		{&domain.ValidationError{Fields: map[string]string{"x": "y"}}, 422, "validation_error"},
	}
	for _, tt := range tests {
		rec, body := do(newTestRouter(&stubEvents{joinErr: tt.err}), "POST", "/events/"+evID+"/registrations", "tok-ana", "")
		errBody, _ := body["error"].(map[string]any)
		if rec.Code != tt.status || errBody["code"] != tt.code {
			t.Errorf("%v: status %d código %v (esperado %d %s)", tt.err, rec.Code, errBody["code"], tt.status, tt.code)
		}
	}
}

func TestHandler_RequiresValidToken(t *testing.T) {
	ev := &stubEvents{}
	for _, tok := range []string{"", "tok-invalido"} {
		if rec, _ := do(newTestRouter(ev), "POST", "/events/"+evID+"/registrations", tok, ""); rec.Code != 401 {
			t.Errorf("token %q: status %d", tok, rec.Code)
		}
	}
	if ev.gotUser != "" {
		t.Error("caso de uso não deveria ser chamado sem autenticação")
	}
}

func TestHandler_CancelReadsOptionalReason(t *testing.T) {
	ev := &stubEvents{}
	if rec, _ := do(newTestRouter(ev), "DELETE", "/events/"+evID, "tok-ana", `{"reason":"chuva"}`); rec.Code != 204 {
		t.Fatalf("status %d", rec.Code)
	}
	if ev.cancel == nil || *ev.cancel != "chuva" {
		t.Errorf("motivo: %v", ev.cancel)
	}
	ev.cancel = nil
	if rec, _ := do(newTestRouter(ev), "DELETE", "/events/"+evID, "tok-ana", ""); rec.Code != 204 || ev.cancel != nil {
		t.Errorf("sem corpo: status %d motivo %v", rec.Code, ev.cancel)
	}
}
