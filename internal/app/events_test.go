package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"find-players/internal/domain"
)

var testNow = time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

// fakeEventRepo guarda eventos em memória. Um mutex faz o papel do SELECT ... FOR UPDATE.
type fakeEventRepo struct {
	mu     sync.Mutex
	events map[string]domain.Event
	regs   map[string]map[string]domain.Gender // eventID -> userID -> gênero
	users  *fakeUserRepo
	nextID int
}

func newFakeEventRepo(users *fakeUserRepo) *fakeEventRepo {
	return &fakeEventRepo{events: map[string]domain.Event{}, regs: map[string]map[string]domain.Gender{}, users: users}
}

func (r *fakeEventRepo) load(id, viewerID string) (domain.Event, error) {
	e, ok := r.events[id]
	if !ok {
		return domain.Event{}, domain.ErrNotFound
	}
	e.MaleCount, e.FemaleCount, e.ViewerRegistered, e.ParticipantCategories = 0, 0, false, nil
	seen := map[domain.Category]bool{}
	for uid, g := range r.regs[id] {
		if g == domain.GenderMasculino {
			e.MaleCount++
		} else {
			e.FemaleCount++
		}
		if c := r.users.byID[uid].Category; !seen[c] {
			seen[c] = true
			e.ParticipantCategories = append(e.ParticipantCategories, c)
		}
		if uid == viewerID {
			e.ViewerRegistered = true
		}
	}
	return e, nil
}

func (r *fakeEventRepo) Create(_ context.Context, e *domain.Event, creatorJoins bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	e.ID = fmt.Sprintf("ev-%d", r.nextID)
	r.events[e.ID] = *e
	r.regs[e.ID] = map[string]domain.Gender{}
	if creatorJoins {
		r.regs[e.ID][e.CreatorID] = r.users.byID[e.CreatorID].Gender
	}
	return nil
}

func (r *fakeEventRepo) FindByID(_ context.Context, id, viewerID string) (domain.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.load(id, viewerID)
}

func (r *fakeEventRepo) List(_ context.Context, f domain.EventFilter) ([]domain.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Event
	for id := range r.events {
		e, _ := r.load(id, f.ViewerID)
		if f.CreatorID != "" && e.CreatorID != f.CreatorID {
			continue
		}
		if _, in := r.regs[id][f.ParticipantID]; f.ParticipantID != "" && !in {
			continue
		}
		if !f.IncludeCancelled && e.Status == domain.EventCancelled {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

func (r *fakeEventRepo) ListParticipants(context.Context, string) ([]domain.Participant, error) {
	return nil, nil
}

func (r *fakeEventRepo) Update(_ context.Context, id, viewerID string, mutate func(*domain.Event) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, err := r.load(id, viewerID)
	if err != nil {
		return err
	}
	if err := mutate(&e); err != nil {
		return err
	}
	r.events[id] = e
	return nil
}

func (r *fakeEventRepo) Register(_ context.Context, eventID, userID string, check func(domain.Event) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, err := r.load(eventID, userID)
	if err != nil {
		return err
	}
	if err := check(e); err != nil {
		return err
	}
	r.regs[eventID][userID] = r.users.byID[userID].Gender
	return nil
}

func (r *fakeEventRepo) Unregister(_ context.Context, eventID, userID string, check func(domain.Event) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, err := r.load(eventID, userID)
	if err != nil {
		return err
	}
	if err := check(e); err != nil {
		return err
	}
	delete(r.regs[eventID], userID)
	return nil
}

// --- helpers ---

type recordingPublisher struct {
	mu      sync.Mutex
	changes []domain.EventChange
}

func (p *recordingPublisher) Publish(_ context.Context, c domain.EventChange) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.changes = append(p.changes, c)
}

func (p *recordingPublisher) types() []domain.ChangeType {
	var out []domain.ChangeType
	for _, c := range p.changes {
		out = append(out, c.Type)
	}
	return out
}

type eventFixture struct {
	svc   *EventService
	users *fakeUserRepo
	repo  *fakeEventRepo
	pub   *recordingPublisher
}

func newEventFixture() eventFixture {
	users := newFakeUserRepo()
	repo := newFakeEventRepo(users)
	pub := &recordingPublisher{}
	return eventFixture{
		svc:   NewEventService(repo, users, pub, func() time.Time { return testNow }),
		users: users,
		repo:  repo,
		pub:   pub,
	}
}

func (f eventFixture) addUser(g domain.Gender) string {
	return f.addUserCat(g, domain.CategoryC)
}

func (f eventFixture) addUserCat(g domain.Gender, c domain.Category) string {
	u := domain.User{Email: fmt.Sprintf("u%d@example.com", len(f.users.byID)), Gender: g, Category: c}
	_ = f.users.Create(context.Background(), &u)
	return u.ID
}

func eventInput(g domain.EventGender, maxPlayers int) domain.EventInput {
	return domain.EventInput{
		StartsAt:   testNow.Add(24 * time.Hour),
		Category:   domain.CategoryC,
		Gender:     g,
		MaxPlayers: maxPlayers,
		Location:   "Arena",
	}
}

// --- testes ---

func TestCreate_WithJoin(t *testing.T) {
	f := newEventFixture()
	creator := f.addUser(domain.GenderFeminino)

	ev, err := f.svc.Create(context.Background(), creator, eventInput(domain.EventFeminino, 4), true)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if ev.Registered() != 1 || !ev.ViewerRegistered {
		t.Errorf("criador deveria estar inscrito: %+v", ev)
	}
}

func TestCreate_JoinWithIncompatibleGender_DoesNotCreate(t *testing.T) {
	f := newEventFixture()
	creator := f.addUser(domain.GenderMasculino)

	_, err := f.svc.Create(context.Background(), creator, eventInput(domain.EventFeminino, 4), true)
	if !errors.Is(err, domain.ErrGenderNotAllowed) {
		t.Fatalf("esperava ErrGenderNotAllowed, veio %v", err)
	}
	if len(f.repo.events) != 0 {
		t.Error("evento não deveria ter sido criado")
	}
}

func TestCreate_OrganizerWithoutJoin(t *testing.T) {
	f := newEventFixture()
	creator := f.addUser(domain.GenderMasculino)

	ev, err := f.svc.Create(context.Background(), creator, eventInput(domain.EventFeminino, 4), false)
	if err != nil {
		t.Fatalf("organizador pode criar evento de outro gênero sem jogar: %v", err)
	}
	if ev.Registered() != 0 {
		t.Errorf("não deveria haver inscritos: %d", ev.Registered())
	}
}

func TestJoin_MistoFillsByGender(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator := f.addUser(domain.GenderMasculino)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventMisto, 4), true)

	h2, h3 := f.addUser(domain.GenderMasculino), f.addUser(domain.GenderMasculino)
	m1, m2, m3 := f.addUser(domain.GenderFeminino), f.addUser(domain.GenderFeminino), f.addUser(domain.GenderFeminino)

	steps := []struct {
		user string
		want error
	}{
		{h2, nil},
		{h3, domain.ErrGenderSpotsFull}, // já há 2 homens em 4 vagas
		{m1, nil},
		{m1, domain.ErrAlreadyRegistered},
		{m2, nil},
		{m3, domain.ErrEventFull},
	}
	for i, s := range steps {
		if _, err := f.svc.Join(ctx, ev.ID, s.user); !errors.Is(err, s.want) {
			t.Fatalf("passo %d: esperava %v, veio %v", i, s.want, err)
		}
	}
}

func TestJoin_ConcurrentLastSpot(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator := f.addUser(domain.GenderMasculino)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventLivre, 4), false)

	players := make([]string, 20)
	for i := range players {
		players[i] = f.addUser(domain.GenderMasculino)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for _, p := range players {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.svc.Join(ctx, ev.ID, p); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if ok != 4 {
		t.Fatalf("esperava exatamente 4 inscrições, vieram %d", ok)
	}
}

func TestLeave(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator := f.addUser(domain.GenderMasculino)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventLivre, 4), true)
	other := f.addUser(domain.GenderFeminino)

	if err := f.svc.Leave(ctx, ev.ID, other); !errors.Is(err, domain.ErrNotRegistered) {
		t.Fatalf("esperava ErrNotRegistered, veio %v", err)
	}
	if err := f.svc.Leave(ctx, ev.ID, creator); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	got, _ := f.svc.events.FindByID(ctx, ev.ID, creator)
	if got.Registered() != 0 {
		t.Errorf("inscrição deveria ter sido removida")
	}
}

func TestUpdateAndCancel_OnlyCreator(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator, other := f.addUser(domain.GenderMasculino), f.addUser(domain.GenderMasculino)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventLivre, 4), false)

	in := eventInput(domain.EventLivre, 6)
	if _, err := f.svc.Update(ctx, ev.ID, other, in); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden, veio %v", err)
	}
	if err := f.svc.Cancel(ctx, ev.ID, other); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden, veio %v", err)
	}

	updated, err := f.svc.Update(ctx, ev.ID, creator, in)
	if err != nil || updated.MaxPlayers != 6 {
		t.Fatalf("edição do criador falhou: %v, %+v", err, updated)
	}

	if err := f.svc.Cancel(ctx, ev.ID, creator); err != nil {
		t.Fatalf("cancelamento falhou: %v", err)
	}
	if _, err := f.svc.Join(ctx, ev.ID, other); !errors.Is(err, domain.ErrEventCancelled) {
		t.Fatalf("inscrição em evento cancelado: esperava ErrEventCancelled, veio %v", err)
	}
	if err := f.svc.Cancel(ctx, ev.ID, creator); !errors.Is(err, domain.ErrEventCancelled) {
		t.Fatalf("cancelar de novo: esperava ErrEventCancelled, veio %v", err)
	}
}

func TestMyEvents(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	me, other := f.addUser(domain.GenderMasculino), f.addUser(domain.GenderMasculino)

	mine, _ := f.svc.Create(ctx, me, eventInput(domain.EventLivre, 4), false)
	theirs, _ := f.svc.Create(ctx, other, eventInput(domain.EventLivre, 4), false)
	_, _ = f.svc.Create(ctx, other, eventInput(domain.EventLivre, 4), false) // não participo
	if _, err := f.svc.Join(ctx, theirs.ID, me); err != nil {
		t.Fatal(err)
	}

	created, joined, err := f.svc.MyEvents(ctx, me, domain.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 || created[0].ID != mine.ID {
		t.Errorf("created errado: %+v", created)
	}
	if len(joined) != 1 || joined[0].ID != theirs.ID {
		t.Errorf("joined errado: %+v", joined)
	}
}

func TestJoin_CategoryRange(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator := f.addUserCat(domain.GenderMasculino, domain.CategoryC)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventLivre, 8), false) // evento C

	tests := []struct {
		cat  domain.Category
		want error
	}{
		{domain.CategoryA, domain.ErrCategoryNotAllowed},
		{domain.CategoryB, nil},
		{domain.CategoryC, nil},
		{domain.CategoryD, nil},
		{domain.CategoryE, domain.ErrCategoryNotAllowed},
	}
	for _, tt := range tests {
		user := f.addUserCat(domain.GenderMasculino, tt.cat)
		if _, err := f.svc.Join(ctx, ev.ID, user); !errors.Is(err, tt.want) {
			t.Errorf("jogador %s em evento C: esperava %v, veio %v", tt.cat, tt.want, err)
		}
	}
}

func TestCreate_JoinChecksCreatorCategory(t *testing.T) {
	f := newEventFixture()
	creator := f.addUserCat(domain.GenderMasculino, domain.CategoryA)

	in := eventInput(domain.EventLivre, 4)
	in.Category = domain.CategoryD
	if _, err := f.svc.Create(context.Background(), creator, in, true); !errors.Is(err, domain.ErrCategoryNotAllowed) {
		t.Fatalf("jogador A entrando no próprio evento D: esperava ErrCategoryNotAllowed, veio %v", err)
	}
	// Sem jogar, pode organizar o evento normalmente.
	if _, err := f.svc.Create(context.Background(), creator, in, false); err != nil {
		t.Fatalf("organizar sem jogar deveria ser permitido: %v", err)
	}
}

func TestUpdate_CategoryMustFitParticipants(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator := f.addUserCat(domain.GenderMasculino, domain.CategoryC)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventLivre, 4), false) // evento C
	d := f.addUserCat(domain.GenderMasculino, domain.CategoryD)
	if _, err := f.svc.Join(ctx, ev.ID, d); err != nil {
		t.Fatal(err)
	}

	in := eventInput(domain.EventLivre, 4)
	in.Category = domain.CategoryB // jogador D não pode jogar em B
	_, err := f.svc.Update(ctx, ev.ID, creator, in)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) || verr.Fields["category"] == "" {
		t.Fatalf("esperava erro de validação em category, veio %v", err)
	}

	in.Category = domain.CategoryE // jogador D pode jogar em E
	if _, err := f.svc.Update(ctx, ev.ID, creator, in); err != nil {
		t.Fatalf("mudança compatível deveria passar: %v", err)
	}
}

func TestEventService_PublishesChanges(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator, player := f.addUser(domain.GenderMasculino), f.addUser(domain.GenderFeminino)
	f.users.byID[player] = func() domain.User { u := f.users.byID[player]; u.Name = "Bia"; return u }()

	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventLivre, 4), false)
	_, _ = f.svc.Join(ctx, ev.ID, player)
	_, _ = f.svc.Join(ctx, ev.ID, player) // falha (já inscrita): não publica
	_ = f.svc.Leave(ctx, ev.ID, player)
	_, _ = f.svc.Update(ctx, ev.ID, creator, eventInput(domain.EventLivre, 6))
	_, _ = f.svc.Update(ctx, ev.ID, player, eventInput(domain.EventLivre, 6)) // falha (não é criador)
	_ = f.svc.Cancel(ctx, ev.ID, creator)

	want := "[event_created player_joined player_left event_updated event_cancelled]"
	if got := fmt.Sprint(f.pub.types()); got != want {
		t.Fatalf("mudanças publicadas:\n got %s\nwant %s", got, want)
	}
	joined := f.pub.changes[1]
	if joined.ActorID != player || joined.ActorName != "Bia" || joined.Event.Registered() != 1 {
		t.Errorf("player_joined deveria trazer ator e evento atualizado: %+v", joined)
	}
	if f.pub.changes[4].Event.Status != domain.EventCancelled {
		t.Errorf("event_cancelled deveria trazer o evento já cancelado")
	}
}
