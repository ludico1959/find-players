package app

import (
	"context"
	"errors"
	"time"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

type EventService struct {
	events    ports.EventRepository
	users     ports.UserRepository
	publisher ports.ChangePublisher
	now       func() time.Time
}

// NewEventService cria o serviço. publisher pode ser nil (nenhuma mudança é publicada).
func NewEventService(events ports.EventRepository, users ports.UserRepository, publisher ports.ChangePublisher, now func() time.Time) *EventService {
	if now == nil {
		now = time.Now
	}
	if publisher == nil {
		publisher = noopPublisher{}
	}
	return &EventService{events: events, users: users, publisher: publisher, now: now}
}

type noopPublisher struct{}

func (noopPublisher) Publish(context.Context, domain.EventChange) {}

// EventDetails é o evento com inscritos e lista de espera.
type EventDetails struct {
	Event        domain.Event
	Participants []domain.Participant
	Waitlist     []domain.WaitlistEntry
}

// MyEvents agrupa os eventos de um usuário.
type MyEvents struct {
	Created    []domain.Event
	Joined     []domain.Event
	Waitlisted []domain.Event
}

// Create cria um evento. Se join for true, o criador já entra como jogador
// (desde que atenda às regras do evento, ex.: gênero e categoria).
func (s *EventService) Create(ctx context.Context, creatorID string, in domain.EventInput, join bool) (domain.Event, error) {
	now := s.now()
	if err := in.Validate(now); err != nil {
		return domain.Event{}, err
	}

	ev := domain.Event{CreatorID: creatorID, Status: domain.EventOpen}
	if err := ev.Apply(in); err != nil {
		return domain.Event{}, err
	}

	creator, err := s.users.FindByID(ctx, creatorID)
	if err != nil {
		return domain.Event{}, err
	}
	if join {
		if err := ev.CheckCanJoin(creator, now); err != nil {
			return domain.Event{}, err
		}
	}

	if err := s.events.Create(ctx, &ev, join); err != nil {
		return domain.Event{}, err
	}
	created, err := s.events.FindByID(ctx, ev.ID, creatorID)
	if err != nil {
		return domain.Event{}, err
	}
	s.publisher.Publish(ctx, domain.EventChange{
		Type: domain.ChangeEventCreated, Event: created, ActorID: creator.ID, ActorName: creator.Name,
	})
	return created, nil
}

func (s *EventService) Get(ctx context.Context, id, viewerID string) (EventDetails, error) {
	ev, err := s.events.FindByID(ctx, id, viewerID)
	if err != nil {
		return EventDetails{}, err
	}
	participants, err := s.events.ListParticipants(ctx, id)
	if err != nil {
		return EventDetails{}, err
	}
	waitlist, err := s.events.ListWaitlist(ctx, id)
	if err != nil {
		return EventDetails{}, err
	}
	return EventDetails{Event: ev, Participants: participants, Waitlist: waitlist}, nil
}

func (s *EventService) List(ctx context.Context, f domain.EventFilter) ([]domain.Event, error) {
	if err := f.Normalize(s.now()); err != nil {
		return nil, err
	}
	return s.events.List(ctx, f)
}

// MyEvents retorna os eventos criados pelo usuário, aqueles em que está inscrito
// e aqueles em que está na lista de espera.
func (s *EventService) MyEvents(ctx context.Context, userID string, f domain.EventFilter) (MyEvents, error) {
	f.ViewerID = userID
	f.IncludeCancelled = true // o usuário precisa ver que um evento dele foi cancelado
	if err := f.Normalize(s.now()); err != nil {
		return MyEvents{}, err
	}

	var res MyEvents
	var err error
	cf := f
	cf.CreatorID = userID
	if res.Created, err = s.events.List(ctx, cf); err != nil {
		return MyEvents{}, err
	}
	jf := f
	jf.ParticipantID = userID
	if res.Joined, err = s.events.List(ctx, jf); err != nil {
		return MyEvents{}, err
	}
	wf := f
	wf.WaitlistUserID = userID
	if res.Waitlisted, err = s.events.List(ctx, wf); err != nil {
		return MyEvents{}, err
	}
	return res, nil
}

// mutate executa uma operação do domínio com o evento travado, recarrega o evento
// (do ponto de vista do ator) e publica as mudanças decorrentes.
func (s *EventService) mutate(
	ctx context.Context, eventID string, actor domain.User, change domain.ChangeType,
	op func(*domain.EventState) (domain.Mutation, error),
) (domain.Event, domain.Mutation, error) {
	var m domain.Mutation
	err := s.events.Mutate(ctx, eventID, func(st *domain.EventState) (domain.Mutation, error) {
		var err error
		m, err = op(st)
		return m, err
	})
	if err != nil {
		return domain.Event{}, domain.Mutation{}, err
	}

	ev, err := s.events.FindByID(ctx, eventID, actor.ID)
	if err != nil {
		return domain.Event{}, domain.Mutation{}, err
	}

	c := domain.EventChange{Type: change, Event: ev, ActorID: actor.ID, ActorName: actor.Name}
	if m.Removed != nil {
		c.TargetID, c.TargetName = m.Removed.UserID, m.Removed.Name
	}
	s.publisher.Publish(ctx, c)
	for _, w := range m.Promoted {
		s.publisher.Publish(ctx, domain.EventChange{
			Type: domain.ChangeWaitlistPromoted, Event: ev, ActorID: w.UserID, ActorName: w.Name,
		})
	}
	return ev, m, nil
}

func (s *EventService) Update(ctx context.Context, id, userID string, in domain.EventInput) (domain.Event, error) {
	now := s.now()
	if err := in.Validate(now); err != nil {
		return domain.Event{}, err
	}
	actor, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return domain.Event{}, err
	}
	ev, _, err := s.mutate(ctx, id, actor, domain.ChangeEventUpdated, func(st *domain.EventState) (domain.Mutation, error) {
		return st.Edit(userID, in, now)
	})
	return ev, err
}

// Cancel marca o evento como cancelado (com motivo opcional). O registro é mantido
// para histórico; inscritos e lista de espera são avisados.
func (s *EventService) Cancel(ctx context.Context, id, userID string, reason *string) error {
	actor, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	now := s.now()
	_, _, err = s.mutate(ctx, id, actor, domain.ChangeEventCancelled, func(st *domain.EventState) (domain.Mutation, error) {
		return st.Cancel(userID, reason, now)
	})
	return err
}

func (s *EventService) Join(ctx context.Context, eventID, userID string) (domain.Event, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return domain.Event{}, err
	}
	now := s.now()
	ev, _, err := s.mutate(ctx, eventID, user, domain.ChangePlayerJoined, func(st *domain.EventState) (domain.Mutation, error) {
		return st.Join(user, now)
	})
	return ev, err
}

// Leave: o jogador desiste (até 2h antes). A vaga vai para a lista de espera.
func (s *EventService) Leave(ctx context.Context, eventID, userID string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	now := s.now()
	_, _, err = s.mutate(ctx, eventID, user, domain.ChangePlayerLeft, func(st *domain.EventState) (domain.Mutation, error) {
		return st.Leave(userID, now)
	})
	return err
}

// RemovePlayer: o organizador remove um inscrito. A vaga vai para a lista de espera.
func (s *EventService) RemovePlayer(ctx context.Context, eventID, actorID, targetID string) (domain.Event, error) {
	actor, err := s.users.FindByID(ctx, actorID)
	if err != nil {
		return domain.Event{}, err
	}
	now := s.now()
	ev, _, err := s.mutate(ctx, eventID, actor, domain.ChangePlayerRemoved, func(st *domain.EventState) (domain.Mutation, error) {
		return st.Remove(actorID, targetID, now)
	})
	return ev, err
}

// JoinWaitlist coloca o usuário na fila de um evento lotado.
func (s *EventService) JoinWaitlist(ctx context.Context, eventID, userID string) (domain.Event, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return domain.Event{}, err
	}
	now := s.now()
	ev, _, err := s.mutate(ctx, eventID, user, domain.ChangeWaitlistJoined, func(st *domain.EventState) (domain.Mutation, error) {
		return st.JoinWaitlist(user, now)
	})
	return ev, err
}

func (s *EventService) LeaveWaitlist(ctx context.Context, eventID, userID string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	_, _, err = s.mutate(ctx, eventID, user, domain.ChangeWaitlistLeft, func(st *domain.EventState) (domain.Mutation, error) {
		return st.LeaveWaitlist(userID)
	})
	return err
}

// futureFilter cobre todos os eventos futuros (sem o limite de intervalo do calendário).
func (s *EventService) futureFilter() domain.EventFilter {
	now := s.now()
	return domain.EventFilter{From: now, To: now.AddDate(10, 0, 0)}
}

// ActiveRegistrations retorna os eventos futuros e abertos em que o usuário está inscrito.
func (s *EventService) ActiveRegistrations(ctx context.Context, userID string) ([]domain.Event, error) {
	f := s.futureFilter()
	f.ParticipantID = userID
	return s.events.List(ctx, f)
}

const accountDeletedReason = "o organizador excluiu a conta"

// WithdrawUser é usado na exclusão de conta: cancela os eventos futuros criados pelo
// usuário (avisando os inscritos) e o retira dos jogos futuros, sem o prazo de 2h,
// liberando as vagas para a lista de espera.
func (s *EventService) WithdrawUser(ctx context.Context, user domain.User) error {
	now := s.now()

	f := s.futureFilter()
	f.CreatorID = user.ID
	created, err := s.events.List(ctx, f)
	if err != nil {
		return err
	}
	reason := accountDeletedReason
	for _, ev := range created {
		_, _, err := s.mutate(ctx, ev.ID, user, domain.ChangeEventCancelled, func(st *domain.EventState) (domain.Mutation, error) {
			return st.Cancel(user.ID, &reason, now)
		})
		if err != nil && !errors.Is(err, domain.ErrEventStarted) && !errors.Is(err, domain.ErrEventCancelled) {
			return err
		}
	}

	joined, err := s.ActiveRegistrations(ctx, user.ID)
	if err != nil {
		return err
	}
	for _, ev := range joined {
		_, _, err := s.mutate(ctx, ev.ID, user, domain.ChangePlayerLeft, func(st *domain.EventState) (domain.Mutation, error) {
			return st.ForceLeave(user.ID, now)
		})
		if err != nil && !errors.Is(err, domain.ErrEventStarted) && !errors.Is(err, domain.ErrNotRegistered) {
			return err
		}
	}
	return nil
}
