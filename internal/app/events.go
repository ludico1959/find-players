package app

import (
	"context"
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

// publish avisa os consumidores (push, WebSocket) sobre uma mudança já confirmada no banco.
func (s *EventService) publish(ctx context.Context, t domain.ChangeType, ev domain.Event, actor domain.User) {
	s.publisher.Publish(ctx, domain.EventChange{Type: t, Event: ev, ActorID: actor.ID, ActorName: actor.Name})
}

// EventDetails é o evento com a lista de inscritos.
type EventDetails struct {
	Event        domain.Event
	Participants []domain.Participant
}

// Create cria um evento. Se join for true, o criador já entra como jogador
// (desde que atenda às regras do evento, ex.: gênero).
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
	s.publish(ctx, domain.ChangeEventCreated, created, creator)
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
	return EventDetails{Event: ev, Participants: participants}, nil
}

func (s *EventService) List(ctx context.Context, f domain.EventFilter) ([]domain.Event, error) {
	if err := f.Normalize(s.now()); err != nil {
		return nil, err
	}
	return s.events.List(ctx, f)
}

// MyEvents retorna os eventos criados pelo usuário e aqueles em que ele está inscrito.
func (s *EventService) MyEvents(ctx context.Context, userID string, f domain.EventFilter) (created, joined []domain.Event, err error) {
	f.ViewerID = userID
	f.IncludeCancelled = true // o usuário precisa ver que um evento dele foi cancelado
	if err := f.Normalize(s.now()); err != nil {
		return nil, nil, err
	}

	cf := f
	cf.CreatorID = userID
	if created, err = s.events.List(ctx, cf); err != nil {
		return nil, nil, err
	}

	jf := f
	jf.ParticipantID = userID
	if joined, err = s.events.List(ctx, jf); err != nil {
		return nil, nil, err
	}
	return created, joined, nil
}

func (s *EventService) Update(ctx context.Context, id, userID string, in domain.EventInput) (domain.Event, error) {
	now := s.now()
	if err := in.Validate(now); err != nil {
		return domain.Event{}, err
	}
	err := s.events.Update(ctx, id, userID, func(ev *domain.Event) error {
		if err := ev.CheckCanManage(userID, now); err != nil {
			return err
		}
		return ev.Apply(in)
	})
	if err != nil {
		return domain.Event{}, err
	}
	return s.reloadAndPublish(ctx, domain.ChangeEventUpdated, id, userID)
}

// reloadAndPublish recarrega o evento após a alteração, publica a mudança e o retorna.
func (s *EventService) reloadAndPublish(ctx context.Context, t domain.ChangeType, eventID, actorID string) (domain.Event, error) {
	ev, err := s.events.FindByID(ctx, eventID, actorID)
	if err != nil {
		return domain.Event{}, err
	}
	actor, err := s.users.FindByID(ctx, actorID)
	if err != nil {
		return domain.Event{}, err
	}
	s.publish(ctx, t, ev, actor)
	return ev, nil
}

// Cancel marca o evento como cancelado. O registro é mantido para histórico e notificações.
func (s *EventService) Cancel(ctx context.Context, id, userID string) error {
	now := s.now()
	err := s.events.Update(ctx, id, userID, func(ev *domain.Event) error {
		if err := ev.CheckCanManage(userID, now); err != nil {
			return err
		}
		ev.Status = domain.EventCancelled
		return nil
	})
	if err != nil {
		return err
	}
	_, err = s.reloadAndPublish(ctx, domain.ChangeEventCancelled, id, userID)
	return err
}

func (s *EventService) Join(ctx context.Context, eventID, userID string) (domain.Event, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return domain.Event{}, err
	}
	now := s.now()
	err = s.events.Register(ctx, eventID, userID, func(ev domain.Event) error {
		return ev.CheckCanJoin(user, now)
	})
	if err != nil {
		return domain.Event{}, err
	}
	ev, err := s.events.FindByID(ctx, eventID, userID)
	if err != nil {
		return domain.Event{}, err
	}
	s.publish(ctx, domain.ChangePlayerJoined, ev, user)
	return ev, nil
}

func (s *EventService) Leave(ctx context.Context, eventID, userID string) error {
	now := s.now()
	err := s.events.Unregister(ctx, eventID, userID, func(ev domain.Event) error {
		return ev.CheckCanLeave(now)
	})
	if err != nil {
		return err
	}
	_, err = s.reloadAndPublish(ctx, domain.ChangePlayerLeft, eventID, userID)
	return err
}
