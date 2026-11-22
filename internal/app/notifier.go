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

// notice é uma mensagem para um grupo de usuários (ou tokens já resolvidos).
type notice struct {
	tokens []string
	title  string
	body   string
}

func (n *PushNotifier) Handle(ctx context.Context, c domain.EventChange) error {
	notices, err := n.plan(ctx, c)
	if err != nil {
		return err
	}

	var msgs []domain.PushMessage
	for _, nt := range notices {
		for _, tok := range nt.tokens {
			msgs = append(msgs, domain.PushMessage{
				To:    tok,
				Title: nt.title,
				Body:  nt.body,
				Data:  map[string]string{"type": string(c.Type), "event_id": c.Event.ID},
			})
		}
	}
	if len(msgs) == 0 {
		return nil
	}

	invalid, err := n.sender.Send(ctx, msgs)
	if len(invalid) > 0 {
		if derr := n.tokens.DeleteTokens(ctx, invalid); derr != nil && err == nil {
			err = derr
		}
	}
	return err
}

// plan define quem recebe o quê para cada tipo de mudança.
func (n *PushNotifier) plan(ctx context.Context, c domain.EventChange) ([]notice, error) {
	ev := c.Event
	when := n.formatWhen(ev.StartsAt)
	var out []notice

	// add resolve os tokens dos usuários e acrescenta a mensagem.
	add := func(userIDs []string, title, body string) error {
		if len(userIDs) == 0 {
			return nil
		}
		toks, err := n.tokens.TokensForUsers(ctx, userIDs)
		if err != nil {
			return err
		}
		out = append(out, notice{tokens: toks, title: title, body: body})
		return nil
	}
	// toCreator avisa o organizador, a menos que ele mesmo seja o autor da ação.
	toCreator := func(title, body string) error {
		if c.ActorID == ev.CreatorID {
			return nil
		}
		return add([]string{ev.CreatorID}, title, body)
	}

	var err error
	switch c.Type {
	case domain.ChangeEventCreated:
		var toks []string
		toks, err = n.tokens.TokensForAudience(ctx, ev.Audience())
		out = append(out, notice{
			tokens: toks,
			title:  fmt.Sprintf("Novo jogo %s · %s", ev.Category, genderLabel(ev.Gender)),
			body:   fmt.Sprintf("%s em %s — %s", when, ev.Venue.Name, spotsLabel(ev.SpotsLeft())),
		})

	case domain.ChangePlayerJoined:
		if ev.SpotsLeft() == 0 {
			err = toCreator("Jogo completo!", fmt.Sprintf("%s entrou e fechou o jogo de %s (%d/%d)", c.ActorName, when, ev.Registered(), ev.MaxPlayers))
		} else {
			err = toCreator("Nova inscrição", fmt.Sprintf("%s entrou no seu jogo de %s (%d/%d)", c.ActorName, when, ev.Registered(), ev.MaxPlayers))
		}

	case domain.ChangePlayerLeft:
		err = toCreator("Saída no seu jogo", fmt.Sprintf("%s saiu do jogo de %s — %s", c.ActorName, when, spotsLabel(ev.SpotsLeft())))

	case domain.ChangePlayerRemoved:
		if c.TargetID == c.ActorID {
			break // organizador removeu a si mesmo
		}
		err = add([]string{c.TargetID}, "Você foi removido de um jogo",
			fmt.Sprintf("%s removeu você do jogo de %s em %s", c.ActorName, when, ev.Venue.Name))

	case domain.ChangeWaitlistPromoted:
		err = add([]string{c.ActorID}, "Abriu vaga! Você está no jogo",
			fmt.Sprintf("Você saiu da lista de espera e está confirmado no jogo de %s em %s", when, ev.Venue.Name))
		if err == nil {
			err = toCreator("Nova inscrição", fmt.Sprintf("%s entrou pela lista de espera no jogo de %s (%d/%d)", c.ActorName, when, ev.Registered(), ev.MaxPlayers))
		}

	case domain.ChangeEventUpdated:
		var ids []string
		if ids, err = n.participantsExcept(ctx, ev.ID, c.ActorID); err == nil {
			err = add(ids, "Jogo alterado", fmt.Sprintf("Confira: agora é %s em %s", when, ev.Venue.Name))
		}

	case domain.ChangeEventCancelled:
		// Inscritos e lista de espera são avisados.
		var ids []string
		if ids, err = n.participantsExcept(ctx, ev.ID, c.ActorID); err == nil {
			var wl []domain.WaitlistEntry
			if wl, err = n.events.ListWaitlist(ctx, ev.ID); err == nil {
				for _, w := range wl {
					ids = append(ids, w.UserID)
				}
				body := fmt.Sprintf("%s cancelou o jogo de %s em %s", c.ActorName, when, ev.Venue.Name)
				if ev.CancelReason != nil {
					body += ". Motivo: " + *ev.CancelReason
				}
				err = add(ids, "Jogo cancelado", body)
			}
		}
	}
	return out, err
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
