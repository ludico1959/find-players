package postgres

// Testes de integração: rodam contra um Postgres real com as migrações aplicadas.
// São ignorados se TEST_DATABASE_URL não estiver definida. Ex.: make test-integration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"find-players/internal/app"
	"find-players/internal/domain"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração")
	}
	pool, err := NewPool(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// createUser insere um usuário com email único e o remove ao final do teste
// (ON DELETE CASCADE apaga eventos e inscrições dele).
func createUser(t *testing.T, repo *UserRepository, g domain.Gender) domain.User {
	t.Helper()
	u := domain.User{
		Name:         "Teste",
		Email:        fmt.Sprintf("it-%d@test.local", time.Now().UnixNano()),
		PasswordHash: "x",
		Gender:       g,
		Category:     domain.CategoryC,
	}
	if err := repo.Create(context.Background(), &u); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = repo.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, u.ID)
	})
	return u
}

func TestIntegration_ConcurrentJoins_NeverOverbook(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	users := NewUserRepository(pool)
	svc := app.NewEventService(NewEventRepository(pool), users, NewVenueRepository(pool), nil, time.Now)

	creator := createUser(t, users, domain.GenderMasculino)
	ev, err := svc.Create(ctx, creator.ID, domain.EventInput{
		StartsAt:   time.Now().Add(24 * time.Hour),
		Category:   domain.CategoryC,
		Gender:     domain.EventMisto,
		MaxPlayers: 4,
		VenueID:    "exemplo-arena-centro",
	}, false)
	if err != nil {
		t.Fatal(err)
	}

	// 10 homens e 10 mulheres tentam entrar ao mesmo tempo num misto de 4 vagas.
	var players []domain.User
	for i := range 20 {
		g := domain.GenderMasculino
		if i%2 == 1 {
			g = domain.GenderFeminino
		}
		players = append(players, createUser(t, users, g))
	}

	var wg sync.WaitGroup
	errs := make([]error, len(players))
	start := make(chan struct{})
	for i, p := range players {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = svc.Join(ctx, ev.ID, p.ID)
		}()
	}
	close(start)
	wg.Wait()

	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, domain.ErrEventFull), errors.Is(err, domain.ErrGenderSpotsFull):
		default:
			t.Errorf("erro inesperado: %v", err)
		}
	}

	got, err := svc.Get(ctx, ev.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if ok != 4 || got.Event.Registered() != 4 {
		t.Fatalf("esperava 4 inscritos, sucesso=%d banco=%d", ok, got.Event.Registered())
	}
	if got.Event.MaleCount != 2 || got.Event.FemaleCount != 2 {
		t.Fatalf("misto deveria ter 2+2, veio %d homens e %d mulheres", got.Event.MaleCount, got.Event.FemaleCount)
	}
}

func TestIntegration_ListFilters(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	users := NewUserRepository(pool)
	repo := NewEventRepository(pool)
	svc := app.NewEventService(repo, users, NewVenueRepository(pool), nil, time.Now)

	creator := createUser(t, users, domain.GenderFeminino)
	base := time.Now().Add(72 * time.Hour).Truncate(time.Second)
	mk := func(offset time.Duration, g domain.EventGender, cat domain.Category) domain.Event {
		ev, err := svc.Create(ctx, creator.ID, domain.EventInput{
			StartsAt: base.Add(offset), Category: cat, Gender: g, MaxPlayers: 4, VenueID: "exemplo-arena-centro",
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	a := mk(0, domain.EventFeminino, domain.CategoryB)
	b := mk(time.Hour, domain.EventLivre, domain.CategoryB)
	c := mk(2*time.Hour, domain.EventFeminino, domain.CategoryD)
	if err := svc.Cancel(ctx, c.ID, creator.ID, nil); err != nil {
		t.Fatal(err)
	}

	list := func(f domain.EventFilter) []string {
		f.From, f.To, f.CreatorID = base.Add(-time.Minute), base.Add(3*time.Hour), creator.ID
		evs, err := repo.List(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, e := range evs {
			ids = append(ids, e.ID)
		}
		return ids
	}

	if got := list(domain.EventFilter{}); fmt.Sprint(got) != fmt.Sprint([]string{a.ID, b.ID}) {
		t.Errorf("sem filtro (sem cancelados, ordenado por data): %v", got)
	}
	if got := list(domain.EventFilter{Gender: domain.EventFeminino}); fmt.Sprint(got) != fmt.Sprint([]string{a.ID}) {
		t.Errorf("filtro gênero: %v", got)
	}
	if got := list(domain.EventFilter{IncludeCancelled: true, Category: domain.CategoryD}); fmt.Sprint(got) != fmt.Sprint([]string{c.ID}) {
		t.Errorf("filtro categoria + cancelados: %v", got)
	}
}

func TestIntegration_WaitlistPromotionAndAccountDeletion(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	users := NewUserRepository(pool)
	svc := app.NewEventService(NewEventRepository(pool), users, NewVenueRepository(pool), nil, time.Now)
	acc := app.NewAccountService(users, plainHasher{}, fakeTokens{}, svc, time.Now)

	org := createUser(t, users, domain.GenderMasculino)
	p1 := createUser(t, users, domain.GenderMasculino)
	w1 := createUser(t, users, domain.GenderMasculino)
	w2 := createUser(t, users, domain.GenderMasculino)
	_ = users.UpdatePassword(ctx, p1.ID, "senha-p1", time.Now())

	ev, err := svc.Create(ctx, org.ID, domain.EventInput{
		StartsAt: time.Now().Add(24 * time.Hour), Category: domain.CategoryC,
		Gender: domain.EventLivre, MaxPlayers: 2, VenueID: "exemplo-arena-centro",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join(ctx, ev.ID, p1.ID); err != nil {
		t.Fatal(err)
	}
	for _, w := range []domain.User{w1, w2} {
		if _, err := svc.JoinWaitlist(ctx, ev.ID, w.ID); err != nil {
			t.Fatal(err)
		}
	}

	// p1 exclui a conta → sai do jogo → w1 (primeiro da fila) é promovido.
	if err := acc.DeleteAccount(ctx, p1.ID, "senha-p1"); err != nil {
		t.Fatal(err)
	}
	d, err := svc.Get(ctx, ev.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range d.Participants {
		names = append(names, p.UserID)
	}
	if fmt.Sprint(names) != fmt.Sprint([]string{org.ID, w1.ID}) {
		t.Errorf("inscritos esperados [org w1], veio %v", names)
	}
	if len(d.Waitlist) != 1 || d.Waitlist[0].UserID != w2.ID {
		t.Errorf("fila deveria ter só w2: %+v", d.Waitlist)
	}

	var name, email string
	var deleted bool
	_ = pool.QueryRow(ctx, `SELECT name, email, deleted_at IS NOT NULL FROM users WHERE id = $1`, p1.ID).Scan(&name, &email, &deleted)
	if name != "Usuário removido" || !deleted || email == p1.Email {
		t.Errorf("conta não anonimizada: %q %q %v", name, email, deleted)
	}
	if _, err := users.FindByEmail(ctx, p1.Email); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("email antigo não deveria mais achar a conta: %v", err)
	}
}

// plainHasher compara senhas em texto puro (só para teste).
type plainHasher struct{}

func (plainHasher) Hash(p string) (string, error) { return p, nil }
func (plainHasher) Compare(h, p string) error {
	if h != p {
		return errors.New("mismatch")
	}
	return nil
}

// fakeTokens emite "token:<id>" (só para teste).
type fakeTokens struct{}

func (fakeTokens) Issue(id string) (string, error) { return "token:" + id, nil }
func (fakeTokens) Parse(string) (string, time.Time, error) {
	return "", time.Time{}, domain.ErrUnauthorized
}

func TestIntegration_ListSearchEligibleAndLimit(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	users := NewUserRepository(pool)
	repo := NewEventRepository(pool)
	svc := app.NewEventService(repo, users, NewVenueRepository(pool), nil, time.Now)

	// Locais só deste teste (removidos no fim), com nomes que exercitam acentos e curingas.
	suffix := fmt.Sprint(time.Now().UnixNano())
	venue := func(name, neighborhood string) string {
		id := fmt.Sprintf("it-%s-%d", suffix, len(name))
		if _, err := pool.Exec(ctx, `INSERT INTO venues (id, name, address, neighborhood, city) VALUES ($1, $2, 'Rua X', $3, 'Cidade Teste')`,
			id, name+" "+suffix, neighborhood); err != nil {
			t.Fatal(err)
		}
		return id
	}
	praca := venue("Arena Praça Central", "Centro")
	beira := venue("Clube Beira-Mar", "Orla")
	pct := venue("Quadra 100% coberta", "Norte")
	under := venue("Quadra_2", "Sul do Lago")

	creator := createUser(t, users, domain.GenderFeminino)
	t.Cleanup(func() {
		// Os eventos saem em cascata com o usuário (createUser); depois os locais podem sair.
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, creator.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM venues WHERE id LIKE $1`, "it-"+suffix+"-%")
	})
	base := time.Now().Add(96 * time.Hour).Truncate(time.Second)
	n := 0
	mk := func(g domain.EventGender, cat domain.Category, venueID string, desc *string) string {
		n++
		ev, err := svc.Create(ctx, creator.ID, domain.EventInput{
			StartsAt: base.Add(time.Duration(n) * time.Minute), Category: cat, Gender: g, MaxPlayers: 4,
			VenueID: venueID, Description: desc,
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		return ev.ID
	}
	obs := "Trazer bolas; quadra coberta perto da praça"
	evPraca := mk(domain.EventLivre, domain.CategoryC, praca, nil)
	evBeira := mk(domain.EventFeminino, domain.CategoryB, beira, &obs)
	evPct := mk(domain.EventMasculino, domain.CategoryA, pct, nil)
	evUnder := mk(domain.EventMisto, domain.CategoryE, under, nil)

	list := func(f domain.EventFilter) []string {
		f.From, f.To, f.CreatorID = base, base.Add(time.Hour), creator.ID
		evs, err := repo.List(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, e := range evs {
			ids = append(ids, e.ID)
		}
		return ids
	}
	eq := func(name string, got []string, want ...string) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(append([]string{}, want...)) {
			t.Errorf("%s: %v, esperado %v", name, got, want)
		}
	}

	eq("sem acento e maiúscula: nome do local e descrição", list(domain.EventFilter{Query: "PRACA"}), evPraca, evBeira)
	eq("bairro do local", list(domain.EventFilter{Query: "orla"}), evBeira)
	eq("% é caractere comum, não curinga", list(domain.EventFilter{Query: "100%"}), evPct)
	eq("_ é caractere comum, não curinga", list(domain.EventFilter{Query: "a_2"}), evUnder)
	eq("SQL na busca é só texto", list(domain.EventFilter{Query: "' OR 1=1 --"}))
	eq("filtro por local", list(domain.EventFilter{VenueID: beira}), evBeira)

	var f domain.EventFilter
	f.RestrictTo(domain.User{Gender: domain.GenderFeminino, Category: domain.CategoryC})
	eq("elegíveis para mulher C", list(f), evPraca, evBeira)
	eq("limite", list(domain.EventFilter{Limit: 2}), evPraca, evBeira)

	// O evento traz os dados do local.
	ev, err := repo.FindByID(ctx, evBeira, "")
	if err != nil || ev.Venue.ID != beira || ev.Venue.Neighborhood != "Orla" || ev.Venue.City != "Cidade Teste" || !ev.Venue.Active {
		t.Errorf("local do evento: %+v, %v", ev.Venue, err)
	}
}

func TestIntegration_Venues(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	venues := NewVenueRepository(pool)

	id := fmt.Sprintf("it-inativo-%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, `INSERT INTO venues (id, name, address, neighborhood, city, active) VALUES ($1, 'Inativo', 'R', 'B', 'C', false)`, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM venues WHERE id = $1`, id) })

	list, err := venues.List(ctx)
	if err != nil || len(list) == 0 {
		t.Fatalf("lista: %v, %v", list, err)
	}
	for i, v := range list {
		if !v.Active || v.ID == id {
			t.Errorf("a lista só deve ter locais ativos: %+v", v)
		}
		if i > 0 && list[i-1].Name > v.Name {
			t.Errorf("fora de ordem alfabética: %q antes de %q", list[i-1].Name, v.Name)
		}
	}
	if v, err := venues.FindByID(ctx, id); err != nil || v.Active {
		t.Errorf("FindByID deve achar também os inativos: %+v, %v", v, err)
	}
	if _, err := venues.FindByID(ctx, "nao-existe"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("inexistente: %v", err)
	}
	// O banco é a última barreira: id fora do formato é recusado.
	if _, err := pool.Exec(ctx, `INSERT INTO venues (id, name, address, neighborhood, city) VALUES ('Com Espaço', 'x', 'x', 'x', 'x')`); err == nil {
		t.Error("o banco deveria recusar id fora do formato")
	}
}
