package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"find-players/internal/domain"
)

type fakePushTokens struct {
	byUser   map[string][]string
	audience []string
	lastAud  domain.Audience
	deleted  []string
}

func (f *fakePushTokens) Save(context.Context, string, string) error   { return nil }
func (f *fakePushTokens) Delete(context.Context, string, string) error { return nil }
func (f *fakePushTokens) DeleteTokens(_ context.Context, t []string) error {
	f.deleted = append(f.deleted, t...)
	return nil
}
func (f *fakePushTokens) TokensForUsers(_ context.Context, ids []string) ([]string, error) {
	var out []string
	for _, id := range ids {
		out = append(out, f.byUser[id]...)
	}
	return out, nil
}
func (f *fakePushTokens) TokensForAudience(_ context.Context, a domain.Audience) ([]string, error) {
	f.lastAud = a
	return f.audience, nil
}

type fakeSender struct {
	sent    []domain.PushMessage
	invalid []string
}

func (s *fakeSender) ValidToken(t string) bool { return strings.HasPrefix(t, "tok-") }

func (s *fakeSender) Send(_ context.Context, msgs []domain.PushMessage) ([]string, error) {
	s.sent = append(s.sent, msgs...)
	return s.invalid, nil
}

type fakeParticipants struct {
	fakeEventRepo
	ps []domain.Participant
	wl []domain.WaitlistEntry
}

func (f *fakeParticipants) ListParticipants(context.Context, string) ([]domain.Participant, error) {
	return f.ps, nil
}

func (f *fakeParticipants) ListWaitlist(context.Context, string) ([]domain.WaitlistEntry, error) {
	return f.wl, nil
}

func newNotifier() (*PushNotifier, *fakePushTokens, *fakeSender, *fakeParticipants) {
	tokens := &fakePushTokens{byUser: map[string][]string{
		"creator": {"tok-creator"},
		"p1":      {"tok-p1a", "tok-p1b"}, // dois aparelhos
		"p2":      {"tok-p2"},
	}}
	sender := &fakeSender{}
	events := &fakeParticipants{ps: []domain.Participant{{UserID: "creator"}, {UserID: "p1"}, {UserID: "p2"}}}
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	return NewPushNotifier(tokens, events, sender, loc), tokens, sender, events
}

// sábado, 21/11/2026 22:00 UTC = 19:00 em São Paulo
var notifEvent = domain.Event{
	ID: "ev-1", CreatorID: "creator", StartsAt: time.Date(2026, 11, 21, 22, 0, 0, 0, time.UTC),
	Category: domain.CategoryC, Gender: domain.EventMisto, MaxPlayers: 4, Venue: domain.Venue{ID: "arena-praia", Name: "Arena Praia"},
	MaleCount: 1, FemaleCount: 1,
}

func recipients(msgs []domain.PushMessage) []string {
	var out []string
	for _, m := range msgs {
		out = append(out, m.To)
	}
	slices.Sort(out)
	return out
}

func TestNotifier_EventCreated_GoesToAudience(t *testing.T) {
	n, tokens, sender, _ := newNotifier()
	tokens.audience = []string{"tok-x", "tok-y"}

	err := n.Handle(context.Background(), domain.EventChange{Type: domain.ChangeEventCreated, Event: notifEvent, ActorID: "creator"})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(recipients(sender.sent)) != "[tok-x tok-y]" {
		t.Errorf("destinatários: %v", recipients(sender.sent))
	}
	if tokens.lastAud.ExcludeUserID != "creator" {
		t.Errorf("criador deveria ser excluído do público")
	}
	m := sender.sent[0]
	if m.Title != "Novo jogo C · Misto" || m.Body != "sáb 21/11 às 19:00 em Arena Praia — 2 vagas" {
		t.Errorf("texto inesperado: %q / %q", m.Title, m.Body)
	}
	if m.Data["event_id"] != "ev-1" || m.Data["type"] != "event_created" {
		t.Errorf("data inesperado: %v", m.Data)
	}
}

func TestNotifier_PlayerJoined_NotifiesCreator(t *testing.T) {
	n, _, sender, _ := newNotifier()
	ev := notifEvent
	ev.MaleCount = 2

	_ = n.Handle(context.Background(), domain.EventChange{Type: domain.ChangePlayerJoined, Event: ev, ActorID: "p1", ActorName: "Hugo"})
	if fmt.Sprint(recipients(sender.sent)) != "[tok-creator]" {
		t.Fatalf("destinatários: %v", recipients(sender.sent))
	}
	if !strings.Contains(sender.sent[0].Body, "Hugo entrou no seu jogo de sáb 21/11 às 19:00 (3/4)") {
		t.Errorf("corpo: %q", sender.sent[0].Body)
	}
}

func TestNotifier_PlayerJoined_FullEvent(t *testing.T) {
	n, _, sender, _ := newNotifier()
	ev := notifEvent
	ev.MaleCount, ev.FemaleCount = 2, 2

	_ = n.Handle(context.Background(), domain.EventChange{Type: domain.ChangePlayerJoined, Event: ev, ActorID: "p1", ActorName: "Hugo"})
	if sender.sent[0].Title != "Jogo completo!" {
		t.Errorf("título: %q", sender.sent[0].Title)
	}
}

func TestNotifier_CreatorOwnActions_NoPush(t *testing.T) {
	n, _, sender, _ := newNotifier()
	for _, ct := range []domain.ChangeType{domain.ChangePlayerJoined, domain.ChangePlayerLeft} {
		_ = n.Handle(context.Background(), domain.EventChange{Type: ct, Event: notifEvent, ActorID: "creator"})
	}
	if len(sender.sent) != 0 {
		t.Errorf("criador não deveria receber push da própria ação: %v", sender.sent)
	}
}

func TestNotifier_Cancelled_NotifiesParticipantsExceptActor(t *testing.T) {
	n, _, sender, _ := newNotifier()

	_ = n.Handle(context.Background(), domain.EventChange{Type: domain.ChangeEventCancelled, Event: notifEvent, ActorID: "creator", ActorName: "Ana"})
	if fmt.Sprint(recipients(sender.sent)) != "[tok-p1a tok-p1b tok-p2]" {
		t.Fatalf("destinatários: %v", recipients(sender.sent))
	}
	if sender.sent[0].Title != "Jogo cancelado" || !strings.Contains(sender.sent[0].Body, "Ana cancelou") {
		t.Errorf("texto: %q / %q", sender.sent[0].Title, sender.sent[0].Body)
	}
}

func TestNotifier_InvalidTokensAreDeleted(t *testing.T) {
	n, tokens, sender, _ := newNotifier()
	sender.invalid = []string{"tok-p2"}

	_ = n.Handle(context.Background(), domain.EventChange{Type: domain.ChangeEventUpdated, Event: notifEvent, ActorID: "creator"})
	if fmt.Sprint(tokens.deleted) != "[tok-p2]" {
		t.Errorf("tokens removidos: %v", tokens.deleted)
	}
}

func TestNotifier_NoRecipients_NoSend(t *testing.T) {
	n, _, sender, events := newNotifier()
	events.ps = []domain.Participant{{UserID: "creator"}}

	_ = n.Handle(context.Background(), domain.EventChange{Type: domain.ChangeEventUpdated, Event: notifEvent, ActorID: "creator"})
	if len(sender.sent) != 0 {
		t.Errorf("não deveria enviar nada: %v", sender.sent)
	}
}

func TestNotifier_Cancelled_IncludesWaitlistAndReason(t *testing.T) {
	n, tokens, sender, events := newNotifier()
	tokens.byUser["w1"] = []string{"tok-w1"}
	events.wl = []domain.WaitlistEntry{{UserID: "w1"}}
	ev := notifEvent
	reason := "choveu"
	ev.CancelReason = &reason

	_ = n.Handle(context.Background(), domain.EventChange{Type: domain.ChangeEventCancelled, Event: ev, ActorID: "creator", ActorName: "Ana"})
	if fmt.Sprint(recipients(sender.sent)) != "[tok-p1a tok-p1b tok-p2 tok-w1]" {
		t.Fatalf("destinatários: %v", recipients(sender.sent))
	}
	if !strings.HasSuffix(sender.sent[0].Body, "Motivo: choveu") {
		t.Errorf("corpo sem motivo: %q", sender.sent[0].Body)
	}
}

func TestNotifier_PlayerRemoved_NotifiesTarget(t *testing.T) {
	n, _, sender, _ := newNotifier()
	_ = n.Handle(context.Background(), domain.EventChange{
		Type: domain.ChangePlayerRemoved, Event: notifEvent, ActorID: "creator", ActorName: "Ana", TargetID: "p2",
	})
	if fmt.Sprint(recipients(sender.sent)) != "[tok-p2]" {
		t.Fatalf("destinatários: %v", recipients(sender.sent))
	}
	if !strings.Contains(sender.sent[0].Body, "Ana removeu você") {
		t.Errorf("corpo: %q", sender.sent[0].Body)
	}
}

func TestNotifier_WaitlistPromoted_NotifiesPlayerAndCreator(t *testing.T) {
	n, _, sender, _ := newNotifier()
	_ = n.Handle(context.Background(), domain.EventChange{
		Type: domain.ChangeWaitlistPromoted, Event: notifEvent, ActorID: "p1", ActorName: "Hugo",
	})
	byTok := map[string]string{}
	for _, m := range sender.sent {
		byTok[m.To] = m.Title
	}
	if byTok["tok-p1a"] != "Abriu vaga! Você está no jogo" || byTok["tok-creator"] != "Nova inscrição" {
		t.Fatalf("mensagens: %v", byTok)
	}
}

func TestNotifier_OrganizerRemovesSelf_NoPush(t *testing.T) {
	n, _, sender, _ := newNotifier()
	_ = n.Handle(context.Background(), domain.EventChange{
		Type: domain.ChangePlayerRemoved, Event: notifEvent, ActorID: "creator", TargetID: "creator",
	})
	if len(sender.sent) != 0 {
		t.Errorf("não deveria enviar push: %v", sender.sent)
	}
}

func TestNotifier_WaitlistJoinedLeft_NoPush(t *testing.T) {
	n, _, sender, _ := newNotifier()
	for _, ct := range []domain.ChangeType{domain.ChangeWaitlistJoined, domain.ChangeWaitlistLeft} {
		_ = n.Handle(context.Background(), domain.EventChange{Type: ct, Event: notifEvent, ActorID: "p1"})
	}
	if len(sender.sent) != 0 {
		t.Errorf("entrar/sair da fila não gera push: %v", sender.sent)
	}
}
