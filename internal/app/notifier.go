package app

import (
	"context"
	"fmt"
	"time"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

// PushNotifier decide quem recebe cada notificação e com qual texto.
// Implementa ports.ChangeHandler.
type PushNotifier struct {
	tokens ports.PushTokenRepository
	events ports.EventRepository
	sender ports.PushSender
	loc    *time.Location // fuso usado para exibir a data do jogo
}

func NewPushNotifier(tokens ports.PushTokenRepository, events ports.EventRepository, sender ports.PushSender, loc *time.Location) *PushNotifier {
	if loc == nil {
		loc = time.UTC
	}
	return &PushNotifier{tokens: tokens, events: events, sender: sender, loc: loc}
}

func (n *PushNotifier) Handle(ctx context.Context, c domain.EventChange) error {
	recipients, title, body, err := n.plan(ctx, c)
	if err != nil || len(recipients) == 0 {
		return err
	}

	msgs := make([]domain.PushMessage, len(recipients))
	for i, tok := range recipients {
		msgs[i] = domain.PushMessage{
			To:    tok,
			Title: title,
			Body:  body,
			Data:  map[string]string{"type": string(c.Type), "event_id": c.Event.ID},
		}
	}

	invalid, err := n.sender.Send(ctx, msgs)
	if len(invalid) > 0 {
		if derr := n.tokens.DeleteTokens(ctx, invalid); derr != nil && err == nil {
			err = derr
		}
	}
	return err
}

// plan retorna os tokens de destino e o texto da notificação.
func (n *PushNotifier) plan(ctx context.Context, c domain.EventChange) (tokens []string, title, body string, err error) {
	ev := c.Event
	when := n.formatWhen(ev.StartsAt)

	switch c.Type {
	case domain.ChangeEventCreated:
		tokens, err = n.tokens.TokensForAudience(ctx, ev.Audience())
		title = fmt.Sprintf("Novo jogo %s · %s", ev.Category, genderLabel(ev.Gender))
		body = fmt.Sprintf("%s em %s — %s", when, ev.Location, spotsLabel(ev.SpotsLeft()))

	case domain.ChangePlayerJoined, domain.ChangePlayerLeft:
		if c.ActorID == ev.CreatorID {
			return nil, "", "", nil // o criador não precisa ser avisado da própria ação
		}
		tokens, err = n.tokens.TokensForUsers(ctx, []string{ev.CreatorID})
		switch {
		case c.Type == domain.ChangePlayerLeft:
			title = "Saída no seu jogo"
			body = fmt.Sprintf("%s saiu do jogo de %s — %s", c.ActorName, when, spotsLabel(ev.SpotsLeft()))
		case ev.SpotsLeft() == 0:
			title = "Jogo completo!"
			body = fmt.Sprintf("%s entrou e fechou o jogo de %s (%d/%d)", c.ActorName, when, ev.Registered(), ev.MaxPlayers)
		default:
			title = "Nova inscrição"
			body = fmt.Sprintf("%s entrou no seu jogo de %s (%d/%d)", c.ActorName, when, ev.Registered(), ev.MaxPlayers)
		}

	case domain.ChangeEventUpdated, domain.ChangeEventCancelled:
		var ids []string
		ids, err = n.participantsExcept(ctx, ev.ID, c.ActorID)
		if err == nil && len(ids) > 0 {
			tokens, err = n.tokens.TokensForUsers(ctx, ids)
		}
		if c.Type == domain.ChangeEventCancelled {
			title = "Jogo cancelado"
			body = fmt.Sprintf("%s cancelou o jogo de %s em %s", c.ActorName, when, ev.Location)
		} else {
			title = "Jogo alterado"
			body = fmt.Sprintf("Confira: agora é %s em %s", when, ev.Location)
		}
	}
	return tokens, title, body, err
}

func (n *PushNotifier) participantsExcept(ctx context.Context, eventID, exclude string) ([]string, error) {
	ps, err := n.events.ListParticipants(ctx, eventID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, p := range ps {
		if p.UserID != exclude {
			ids = append(ids, p.UserID)
		}
	}
	return ids, nil
}

var weekdays = [...]string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}

// formatWhen formata como "sáb 21/11 às 19:00" no fuso configurado.
func (n *PushNotifier) formatWhen(t time.Time) string {
	t = t.In(n.loc)
	return fmt.Sprintf("%s %s às %s", weekdays[t.Weekday()], t.Format("02/01"), t.Format("15:04"))
}

func genderLabel(g domain.EventGender) string {
	switch g {
	case domain.EventMasculino:
		return "Masculino"
	case domain.EventFeminino:
		return "Feminino"
	case domain.EventMisto:
		return "Misto"
	default:
		return "Livre"
	}
}

func spotsLabel(n int) string {
	switch n {
	case 0:
		return "sem vagas"
	case 1:
		return "1 vaga"
	default:
		return fmt.Sprintf("%d vagas", n)
	}
}
