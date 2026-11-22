package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"find-players/internal/domain"
)

var testNow = time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

// fakeEventRepo guarda eventos em memória. Um mutex faz o papel do SELECT ... FOR UPDATE.
type fakeEventRepo struct {
	mu       sync.Mutex
	events   map[string]domain.Event
	regs     map[string][]string // eventID -> userIDs (ordem de inscrição)
	waitlist map[string][]string // eventID -> userIDs (ordem de chegada)
	users    *fakeUserRepo
	nextID   int
}

func newFakeEventRepo(users *fakeUserRepo) *fakeEventRepo {
	return &fakeEventRepo{
		events: map[string]domain.Event{}, regs: map[string][]string{},
		waitlist: map[string][]string{}, users: users,
	}
}

func (r *fakeEventRepo) state(id string) (*domain.EventState, error) {
	e, ok := r.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if v, ok := testVenues.byID[e.Venue.ID]; ok {
		e.Venue = v // como o JOIN com venues no repositório real
	}
	var ps []domain.Participant
	for _, uid := range r.regs[id] {
		u := r.users.byID[uid]
		ps = append(ps, domain.Participant{UserID: uid, Name: u.Name, Gender: u.Gender, Category: u.Category})
	}
	var wl []domain.WaitlistEntry
	for _, uid := range r.waitlist[id] {
		u := r.users.byID[uid]
		wl = append(wl, domain.WaitlistEntry{UserID: uid, Name: u.Name, Gender: u.Gender, Category: u.Category})
	}
	return domain.NewEventState(e, ps, wl), nil
}

func (r *fakeEventRepo) load(id, viewerID string) (domain.Event, error) {
	st, err := r.state(id)
	if err != nil {
		return domain.Event{}, err
	}
	e := st.Event
	e.ViewerRegistered = slices.Contains(r.regs[id], viewerID)
	e.ViewerWaitlisted = slices.Contains(r.waitlist[id], viewerID)
	return e, nil
}

func (r *fakeEventRepo) Create(_ context.Context, e *domain.Event, creatorJoins bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	e.ID = fmt.Sprintf("ev-%d", r.nextID)
	r.events[e.ID] = *e
	if creatorJoins {
		r.regs[e.ID] = []string{e.CreatorID}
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
		switch {
		case f.CreatorID != "" && e.CreatorID != f.CreatorID,
			f.ParticipantID != "" && !slices.Contains(r.regs[id], f.ParticipantID),
			f.WaitlistUserID != "" && !slices.Contains(r.waitlist[id], f.WaitlistUserID),
			!f.IncludeCancelled && e.Status == domain.EventCancelled,
			len(f.Genders) > 0 && !slices.Contains(f.Genders, e.Gender),
			len(f.Categories) > 0 && !slices.Contains(f.Categories, e.Category),
			e.StartsAt.Before(f.From):
			continue
		}
		out = append(out, e)
	}
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (r *fakeEventRepo) ListParticipants(_ context.Context, id string) ([]domain.Participant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, err := r.state(id)
	if err != nil {
		return nil, err
	}
	return st.Participants, nil
}

func (r *fakeEventRepo) ListWaitlist(_ context.Context, id string) ([]domain.WaitlistEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, err := r.state(id)
	if err != nil {
		return nil, err
	}
	return st.Waitlist, nil
}

func (r *fakeEventRepo) Mutate(_ context.Context, id string, fn func(*domain.EventState) (domain.Mutation, error)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, err := r.state(id)
	if err != nil {
		return err
	}
	m, err := fn(st)
	if err != nil {
		return err
	}
	if m.UpdateEvent {
		r.events[id] = st.Event
	}
	r.regs[id] = slices.DeleteFunc(r.regs[id], func(u string) bool { return slices.Contains(m.RemoveRegistrations, u) })
	r.waitlist[id] = slices.DeleteFunc(r.waitlist[id], func(u string) bool { return slices.Contains(m.RemoveWaitlist, u) })
	r.regs[id] = append(r.regs[id], m.AddRegistrations...)
	r.waitlist[id] = append(r.waitlist[id], m.AddWaitlist...)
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

// fakeVenueRepo: locais pré-cadastrados em memória.
type fakeVenueRepo struct{ byID map[string]domain.Venue }

func (r fakeVenueRepo) List(context.Context) ([]domain.Venue, error) {
	var out []domain.Venue
	for _, v := range r.byID {
		if v.Active {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b domain.Venue) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (r fakeVenueRepo) FindByID(_ context.Context, id string) (domain.Venue, error) {
	v, ok := r.byID[id]
	if !ok {
		return domain.Venue{}, domain.ErrNotFound
	}
	return v, nil
}

var testVenues = fakeVenueRepo{byID: map[string]domain.Venue{
	"arena-centro": {ID: "arena-centro", Name: "Arena Centro", Address: "Rua A, 1", Neighborhood: "Centro", City: "Cidade", Active: true},
	"quadra-sul":   {ID: "quadra-sul", Name: "Quadra Sul", Address: "Rua B, 2", Neighborhood: "Sul", City: "Cidade", Active: true},
	"desativada":   {ID: "desativada", Name: "Arena Antiga", Address: "Rua C, 3", Neighborhood: "Norte", City: "Cidade", Active: false},
}}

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
		svc:   NewEventService(repo, users, testVenues, pub, func() time.Time { return testNow }),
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
		VenueID:    "arena-centro",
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
	if err := f.svc.Cancel(ctx, ev.ID, other, nil); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden, veio %v", err)
	}

	updated, err := f.svc.Update(ctx, ev.ID, creator, in)
	if err != nil || updated.MaxPlayers != 6 {
		t.Fatalf("edição do criador falhou: %v, %+v", err, updated)
	}

	if err := f.svc.Cancel(ctx, ev.ID, creator, nil); err != nil {
		t.Fatalf("cancelamento falhou: %v", err)
	}
	if _, err := f.svc.Join(ctx, ev.ID, other); !errors.Is(err, domain.ErrEventCancelled) {
		t.Fatalf("inscrição em evento cancelado: esperava ErrEventCancelled, veio %v", err)
	}
	if err := f.svc.Cancel(ctx, ev.ID, creator, nil); !errors.Is(err, domain.ErrEventCancelled) {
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

	my, err := f.svc.MyEvents(ctx, me, domain.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	created, joined := my.Created, my.Joined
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
	_ = f.svc.Cancel(ctx, ev.ID, creator, nil)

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

func TestWaitlistFlow_LeavePromotesAndPublishes(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator := f.addUser(domain.GenderMasculino)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventLivre, 2), true)
	p2, w1 := f.addUser(domain.GenderMasculino), f.addUser(domain.GenderMasculino)

	if _, err := f.svc.Join(ctx, ev.ID, p2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Join(ctx, ev.ID, w1); !errors.Is(err, domain.ErrEventFull) {
		t.Fatalf("esperava lotado, veio %v", err)
	}
	got, err := f.svc.JoinWaitlist(ctx, ev.ID, w1)
	if err != nil || !got.ViewerWaitlisted || got.WaitlistCount != 1 {
		t.Fatalf("entrar na fila: %+v, %v", got, err)
	}

	f.pub.changes = nil
	if err := f.svc.Leave(ctx, ev.ID, p2); err != nil {
		t.Fatal(err)
	}
	after, _ := f.svc.events.FindByID(ctx, ev.ID, w1)
	if !after.ViewerRegistered || after.WaitlistCount != 0 {
		t.Errorf("w1 deveria ter sido promovido: %+v", after)
	}
	if fmt.Sprint(f.pub.types()) != "[player_left waitlist_promoted]" || f.pub.changes[1].ActorID != w1 {
		t.Errorf("mudanças: %v", f.pub.changes)
	}
}

func TestRemovePlayer_PublishesTarget(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator, p := f.addUser(domain.GenderMasculino), f.addUser(domain.GenderMasculino)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventLivre, 4), false)
	_, _ = f.svc.Join(ctx, ev.ID, p)

	if _, err := f.svc.RemovePlayer(ctx, ev.ID, p, creator); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("jogador removendo outro: esperava ErrForbidden, veio %v", err)
	}
	f.pub.changes = nil
	got, err := f.svc.RemovePlayer(ctx, ev.ID, creator, p)
	if err != nil || got.Registered() != 0 {
		t.Fatalf("remoção: %+v, %v", got, err)
	}
	if c := f.pub.changes[0]; c.Type != domain.ChangePlayerRemoved || c.TargetID != p {
		t.Errorf("mudança: %+v", c)
	}
}

// --- conta ---

func newAccountFixture() (eventFixture, *AccountService) {
	f := newEventFixture()
	return f, NewAccountService(f.users, &fakeHasher{}, fakeTokens{}, f.svc, time.Now)
}

func TestUpdateProfile_BlocksIncompatibleChange(t *testing.T) {
	f, acc := newAccountFixture()
	ctx := context.Background()
	creator, me := f.addUser(domain.GenderMasculino), f.addUser(domain.GenderMasculino)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventMasculino, 4), false) // evento C, masculino
	_, _ = f.svc.Join(ctx, ev.ID, me)

	a := domain.CategoryA
	if _, err := acc.UpdateProfile(ctx, me, domain.UserUpdate{Category: &a}); err == nil {
		t.Error("C → A com inscrição em jogo C deveria ser recusado")
	}
	fem := domain.GenderFeminino
	if _, err := acc.UpdateProfile(ctx, me, domain.UserUpdate{Gender: &fem}); err == nil {
		t.Error("mudar gênero estando num jogo masculino deveria ser recusado")
	}
	b, name := domain.CategoryB, "  Novo Nome "
	u, err := acc.UpdateProfile(ctx, me, domain.UserUpdate{Category: &b, Name: &name})
	if err != nil || u.Category != domain.CategoryB || u.Name != "Novo Nome" {
		t.Fatalf("C → B deveria passar: %+v, %v", u, err)
	}
}

func TestChangePassword(t *testing.T) {
	f, acc := newAccountFixture()
	ctx := context.Background()
	me := f.addUser(domain.GenderMasculino)
	_ = f.users.UpdatePassword(ctx, me, "hash:senhaantiga", time.Time{})

	if _, err := acc.ChangePassword(ctx, me, "errada123", "senhanova1"); err == nil {
		t.Error("senha atual errada deveria ser recusada")
	}
	if _, err := acc.ChangePassword(ctx, me, "senhaantiga", "curta"); err == nil {
		t.Error("nova senha curta deveria ser recusada")
	}
	if !f.users.byID[me].PasswordChangedAt.IsZero() {
		t.Error("tentativas recusadas não podem registrar troca de senha")
	}
	token, err := acc.ChangePassword(ctx, me, "senhaantiga", "senhanova1")
	if err != nil {
		t.Fatal(err)
	}
	if token != "token:"+me {
		t.Errorf("deveria devolver um token novo para o aparelho atual, veio %q", token)
	}
	if u := f.users.byID[me]; u.PasswordHash != "hash:senhanova1" || u.PasswordChangedAt.IsZero() {
		t.Errorf("senha/data da troca não foram atualizadas: %+v", u)
	}
}

func TestDeleteAccount_CancelsCreatedAndLeavesJoined(t *testing.T) {
	f, acc := newAccountFixture()
	ctx := context.Background()
	me, other, waiter := f.addUser(domain.GenderMasculino), f.addUser(domain.GenderMasculino), f.addUser(domain.GenderMasculino)
	_ = f.users.UpdatePassword(ctx, me, "hash:minhasenha", time.Time{})

	mine, _ := f.svc.Create(ctx, me, eventInput(domain.EventLivre, 4), false)
	_, _ = f.svc.Join(ctx, mine.ID, other)

	// Jogo do outro, lotado comigo dentro e alguém na fila; começa em 1h (dentro do prazo de 2h).
	in := eventInput(domain.EventLivre, 2)
	in.StartsAt = testNow.Add(time.Hour)
	theirs, _ := f.svc.Create(ctx, other, in, true)
	_, _ = f.svc.Join(ctx, theirs.ID, me)
	_, _ = f.svc.JoinWaitlist(ctx, theirs.ID, waiter)

	if err := acc.DeleteAccount(ctx, me, "errada"); err == nil {
		t.Fatal("senha errada deveria impedir a exclusão")
	}
	f.pub.changes = nil
	if err := acc.DeleteAccount(ctx, me, "minhasenha"); err != nil {
		t.Fatal(err)
	}

	if ev, _ := f.svc.events.FindByID(ctx, mine.ID, ""); ev.Status != domain.EventCancelled || ev.CancelReason == nil {
		t.Errorf("evento criado deveria estar cancelado com motivo: %+v", ev)
	}
	if ev, _ := f.svc.events.FindByID(ctx, theirs.ID, waiter); !ev.ViewerRegistered {
		t.Errorf("vaga liberada deveria ir para a fila, mesmo dentro do prazo de 2h: %+v", ev)
	}
	if _, err := f.users.FindByID(ctx, me); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("conta deveria estar anonimizada")
	}
	if fmt.Sprint(f.pub.types()) != "[event_cancelled player_left waitlist_promoted]" {
		t.Errorf("mudanças publicadas: %v", f.pub.types())
	}
}

func TestWaitlistJoinLeave_PublishesForRealtime(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	creator, w := f.addUser(domain.GenderMasculino), f.addUser(domain.GenderMasculino)
	ev, _ := f.svc.Create(ctx, creator, eventInput(domain.EventLivre, 2), true)
	_, _ = f.svc.Join(ctx, ev.ID, f.addUser(domain.GenderMasculino))

	f.pub.changes = nil
	if _, err := f.svc.JoinWaitlist(ctx, ev.ID, w); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.LeaveWaitlist(ctx, ev.ID, w); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(f.pub.types()); got != "[waitlist_joined waitlist_left]" {
		t.Fatalf("mudanças: %s", got)
	}
	if f.pub.changes[0].Event.WaitlistCount != 1 || f.pub.changes[1].Event.WaitlistCount != 0 {
		t.Errorf("contadores: %d, %d", f.pub.changes[0].Event.WaitlistCount, f.pub.changes[1].Event.WaitlistCount)
	}
}

func TestList_OnlyEligible(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	org := f.addUserCat(domain.GenderFeminino, domain.CategoryC)
	mk := func(g domain.EventGender, c domain.Category) string {
		in := eventInput(g, 4)
		in.Category = c
		ev, err := f.svc.Create(ctx, org, in, false)
		if err != nil {
			t.Fatal(err)
		}
		return ev.ID
	}
	femC, livreB, mascC, livreE := mk(domain.EventFeminino, domain.CategoryC), mk(domain.EventLivre, domain.CategoryB),
		mk(domain.EventMasculino, domain.CategoryC), mk(domain.EventLivre, domain.CategoryE)
	me := f.addUserCat(domain.GenderFeminino, domain.CategoryC)

	ids := func(only bool) map[string]bool {
		page, err := f.svc.List(ctx, domain.EventFilter{From: testNow, ViewerID: me, OnlyEligible: only})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, e := range page.Events {
			out[e.ID] = true
		}
		return out
	}
	if all := ids(false); len(all) != 4 {
		t.Errorf("sem filtro: %d eventos, esperado 4", len(all))
	}
	got := ids(true)
	if !got[femC] || !got[livreB] || got[mascC] || got[livreE] || len(got) != 2 {
		t.Errorf("elegíveis para mulher C: %v (esperado feminino C e livre B)", got)
	}
}

func TestList_TruncatesAboveMax(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	org := f.addUser(domain.GenderMasculino)
	for i := 0; i < domain.MaxListResults+1; i++ {
		if _, err := f.svc.Create(ctx, org, eventInput(domain.EventLivre, 4), false); err != nil {
			t.Fatal(err)
		}
	}
	page, err := f.svc.List(ctx, domain.EventFilter{From: testNow})
	if err != nil {
		t.Fatal(err)
	}
	if !page.Truncated || len(page.Events) != domain.MaxListResults {
		t.Errorf("esperava %d eventos e truncated=true, veio %d e %v", domain.MaxListResults, len(page.Events), page.Truncated)
	}
}

func TestVenues_OnlyRegisteredAndActive(t *testing.T) {
	f := newEventFixture()
	ctx := context.Background()
	org := f.addUser(domain.GenderMasculino)
	fieldIs := func(t *testing.T, err error, want string) {
		t.Helper()
		var verr *domain.ValidationError
		if !errors.As(err, &verr) || verr.Fields["venue_id"] != want {
			t.Errorf("esperava venue_id = %q, veio %v", want, err)
		}
	}

	in := eventInput(domain.EventLivre, 4)
	in.VenueID = "nao-existe"
	_, err := f.svc.Create(ctx, org, in, false)
	fieldIs(t, err, domain.VenueNotFoundMsg)

	in.VenueID = "desativada"
	_, err = f.svc.Create(ctx, org, in, false)
	fieldIs(t, err, domain.VenueInactiveMsg)

	ev, err := f.svc.Create(ctx, org, eventInput(domain.EventLivre, 4), false)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Venue.Name != "Arena Centro" || ev.Venue.Neighborhood != "Centro" {
		t.Errorf("evento deveria trazer os dados do local: %+v", ev.Venue)
	}

	// Trocar de local: para outro ativo, sim; para um desativado, não.
	in = eventInput(domain.EventLivre, 4)
	in.VenueID = "quadra-sul"
	if ev, err = f.svc.Update(ctx, ev.ID, org, in); err != nil || ev.Venue.Name != "Quadra Sul" {
		t.Fatalf("troca para local ativo: %+v, %v", ev.Venue, err)
	}
	in.VenueID = "desativada"
	_, err = f.svc.Update(ctx, ev.ID, org, in)
	fieldIs(t, err, domain.VenueInactiveMsg)

	// Evento que já está num local desativado continua editável sem trocar de local.
	old := f.repo.events[ev.ID]
	old.Venue = domain.Venue{ID: "desativada"}
	f.repo.events[ev.ID] = old
	in.MaxPlayers = 6
	if _, err := f.svc.Update(ctx, ev.ID, org, in); err != nil {
		t.Errorf("manter o local desativado deveria ser permitido: %v", err)
	}

	venues, _ := f.svc.ListVenues(ctx)
	var names []string
	for _, v := range venues {
		names = append(names, v.Name)
	}
	if strings.Join(names, ",") != "Arena Centro,Quadra Sul" {
		t.Errorf("lista deve ter só os ativos, em ordem alfabética: %v", names)
	}
}
