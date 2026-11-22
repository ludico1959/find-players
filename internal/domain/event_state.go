package domain

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// LeaveDeadline é a antecedência mínima para o jogador desistir de uma partida.
const LeaveDeadline = 2 * time.Hour

const CancelReasonMaxLength = 200

// WaitlistEntry é um jogador na lista de espera (ordem de chegada).
type WaitlistEntry struct {
	UserID   string
	Name     string
	Gender   Gender
	Category Category
	JoinedAt time.Time
}

// EventState é o estado completo de um evento (evento + inscritos + lista de espera),
// carregado com o evento TRAVADO no banco. As operações abaixo aplicam as regras de
// negócio e devolvem uma Mutation, que o repositório persiste na mesma transação.
type EventState struct {
	Event        Event
	Participants []Participant
	Waitlist     []WaitlistEntry
}

// Mutation descreve as alterações a persistir após uma operação no EventState.
type Mutation struct {
	UpdateEvent         bool // persistir os campos editáveis, status e motivo de cancelamento
	AddRegistrations    []string
	RemoveRegistrations []string
	AddWaitlist         []string
	RemoveWaitlist      []string

	// Informativos (para notificações): quem saiu da lista de espera e entrou no jogo,
	// e o jogador removido pelo organizador.
	Promoted []WaitlistEntry
	Removed  *Participant
}

func NewEventState(ev Event, participants []Participant, waitlist []WaitlistEntry) *EventState {
	// Cópias: as operações alteram as listas e não devem afetar quem as forneceu.
	s := &EventState{Event: ev, Participants: slices.Clone(participants), Waitlist: slices.Clone(waitlist)}
	s.Event.ViewerRegistered, s.Event.ViewerWaitlisted = false, false
	s.recount()
	return s
}

// recount recalcula as contagens do evento a partir das listas.
func (s *EventState) recount() {
	e := &s.Event
	e.MaleCount, e.FemaleCount, e.ParticipantCategories = 0, 0, nil
	for _, p := range s.Participants {
		switch p.Gender {
		case GenderMasculino:
			e.MaleCount++
		case GenderFeminino:
			e.FemaleCount++
		}
		if !slices.Contains(e.ParticipantCategories, p.Category) {
			e.ParticipantCategories = append(e.ParticipantCategories, p.Category)
		}
	}
	e.WaitlistCount = len(s.Waitlist)
}

func (s *EventState) participant(userID string) (Participant, bool) {
	for _, p := range s.Participants {
		if p.UserID == userID {
			return p, true
		}
	}
	return Participant{}, false
}

func (s *EventState) isWaitlisted(userID string) bool {
	return slices.ContainsFunc(s.Waitlist, func(w WaitlistEntry) bool { return w.UserID == userID })
}

// Join inscreve o jogador, se houver vaga para ele.
func (s *EventState) Join(u User, now time.Time) (Mutation, error) {
	if _, ok := s.participant(u.ID); ok {
		return Mutation{}, ErrAlreadyRegistered
	}
	if err := s.Event.CheckCanJoin(u, now); err != nil {
		return Mutation{}, err
	}
	m := Mutation{AddRegistrations: []string{u.ID}}
	if s.isWaitlisted(u.ID) {
		m.RemoveWaitlist = []string{u.ID}
	}
	return m, nil
}

// JoinWaitlist coloca o jogador na fila. Só é permitido quando não há vaga para ele
// (evento lotado ou, no misto, sem vaga para o seu gênero).
func (s *EventState) JoinWaitlist(u User, now time.Time) (Mutation, error) {
	if _, ok := s.participant(u.ID); ok {
		return Mutation{}, ErrAlreadyRegistered
	}
	if s.isWaitlisted(u.ID) {
		return Mutation{}, ErrAlreadyWaitlisted
	}
	switch err := s.Event.CheckCanJoin(u, now); err {
	case nil:
		return Mutation{}, ErrEventHasSpots
	case ErrEventFull, ErrGenderSpotsFull:
		return Mutation{AddWaitlist: []string{u.ID}}, nil
	default:
		return Mutation{}, err
	}
}

func (s *EventState) LeaveWaitlist(userID string) (Mutation, error) {
	if !s.isWaitlisted(userID) {
		return Mutation{}, ErrNotWaitlisted
	}
	return Mutation{RemoveWaitlist: []string{userID}}, nil
}

// Leave: o jogador desiste. Permitido até LeaveDeadline antes do início.
// A vaga liberada é oferecida à lista de espera.
func (s *EventState) Leave(userID string, now time.Time) (Mutation, error) {
	if _, ok := s.participant(userID); !ok {
		return Mutation{}, ErrNotRegistered
	}
	if s.Event.hasStarted(now) {
		return Mutation{}, ErrEventStarted
	}
	if !now.Before(s.Event.StartsAt.Add(-LeaveDeadline)) {
		return Mutation{}, ErrLeaveDeadline
	}
	return s.removeAndPromote(userID, now), nil
}

// ForceLeave remove o jogador ignorando o prazo de desistência (usado na exclusão de conta).
func (s *EventState) ForceLeave(userID string, now time.Time) (Mutation, error) {
	if _, ok := s.participant(userID); !ok {
		return Mutation{}, ErrNotRegistered
	}
	if s.Event.hasStarted(now) {
		return Mutation{}, ErrEventStarted
	}
	return s.removeAndPromote(userID, now), nil
}

// Remove: o organizador remove um inscrito (a qualquer momento antes do início).
func (s *EventState) Remove(actorID, targetID string, now time.Time) (Mutation, error) {
	if err := s.Event.CheckCanManage(actorID, now); err != nil {
		return Mutation{}, err
	}
	p, ok := s.participant(targetID)
	if !ok {
		return Mutation{}, ErrPlayerNotRegistered
	}
	m := s.removeAndPromote(targetID, now)
	m.Removed = &p
	return m, nil
}

// Edit aplica a edição do organizador; se abrir vagas (ex.: mais jogadores), promove a fila.
func (s *EventState) Edit(actorID string, in EventInput, now time.Time) (Mutation, error) {
	if err := s.Event.CheckCanManage(actorID, now); err != nil {
		return Mutation{}, err
	}
	if err := s.Event.Apply(in); err != nil {
		return Mutation{}, err
	}
	m := Mutation{UpdateEvent: true}
	s.promote(&m, now)
	return m, nil
}

// Cancel cancela o evento com um motivo opcional.
func (s *EventState) Cancel(actorID string, reason *string, now time.Time) (Mutation, error) {
	if err := s.Event.CheckCanManage(actorID, now); err != nil {
		return Mutation{}, err
	}
	if reason != nil {
		r := strings.TrimSpace(*reason)
		switch {
		case r == "":
			reason = nil
		case utf8.RuneCountInString(r) > CancelReasonMaxLength:
			return Mutation{}, &ValidationError{Fields: map[string]string{"reason": "deve ter no máximo 200 caracteres"}}
		case HasControlChars(r, true):
			return Mutation{}, &ValidationError{Fields: map[string]string{"reason": invalidTextMsg}}
		default:
			reason = &r
		}
	}
	s.Event.Status = EventCancelled
	s.Event.CancelReason = reason
	return Mutation{UpdateEvent: true}, nil
}

func (s *EventState) removeAndPromote(userID string, now time.Time) Mutation {
	s.Participants = slices.DeleteFunc(s.Participants, func(p Participant) bool { return p.UserID == userID })
	s.recount()
	m := Mutation{RemoveRegistrations: []string{userID}}
	s.promote(&m, now)
	return m
}

// promote preenche as vagas abertas com a lista de espera, em ordem de chegada,
// pulando quem não puder entrar no momento (ex.: no misto, vaga só para o outro gênero).
func (s *EventState) promote(m *Mutation, now time.Time) {
	var remaining []WaitlistEntry
	for _, w := range s.Waitlist {
		u := User{ID: w.UserID, Gender: w.Gender, Category: w.Category}
		if s.Event.CheckCanJoin(u, now) != nil {
			remaining = append(remaining, w)
			continue
		}
		s.Participants = append(s.Participants, Participant{
			UserID: w.UserID, Name: w.Name, Gender: w.Gender, Category: w.Category, RegisteredAt: now,
		})
		s.recount()
		m.AddRegistrations = append(m.AddRegistrations, w.UserID)
		m.RemoveWaitlist = append(m.RemoveWaitlist, w.UserID)
		m.Promoted = append(m.Promoted, w)
	}
	s.Waitlist = remaining
	s.recount()
}
