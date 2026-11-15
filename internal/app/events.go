package app

import (
	"context"
	"time"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

type EventService struct {
	events ports.EventRepository
	users  ports.UserRepository
	now    func() time.Time
}

func NewEventService(events ports.EventRepository, users ports.UserRepository, now func() time.Time) *EventService {
	if now == nil {
		now = time.Now
	}
	return &EventService{events: events, users: users, now: now}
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

	if join {
		creator, err := s.users.FindByID(ctx, creatorID)
		if err != nil {
			return domain.Event{}, err
		}
		if err := ev.CheckCanJoin(creator, now); err != nil {
			return domain.Event{}, err
		}
	}

	if err := s.events.Create(ctx, &ev, join); err != nil {
		return domain.Event{}, err
	}
	return s.events.FindByID(ctx, ev.ID, creatorID)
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
	return s.events.FindByID(ctx, id, userID)
}

// Cancel marca o evento como cancelado. O registro é mantido para histórico e notificações.
func (s *EventService) Cancel(ctx context.Context, id, userID string) error {
	now := s.now()
	return s.events.Update(ctx, id, userID, func(ev *domain.Event) error {
		if err := ev.CheckCanManage(userID, now); err != nil {
			return err
		}
		ev.Status = domain.EventCancelled
		return nil
	})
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
	return s.events.FindByID(ctx, eventID, userID)
}

func (s *EventService) Leave(ctx context.Context, eventID, userID string) error {
	now := s.now()
	return s.events.Unregister(ctx, eventID, userID, func(ev domain.Event) error {
		return ev.CheckCanLeave(now)
	})
}
