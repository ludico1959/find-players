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
	svc := app.NewEventService(NewEventRepository(pool), users, nil, time.Now)

	creator := createUser(t, users, domain.GenderMasculino)
	ev, err := svc.Create(ctx, creator.ID, domain.EventInput{
		StartsAt:   time.Now().Add(24 * time.Hour),
		Category:   domain.CategoryC,
		Gender:     domain.EventMisto,
		MaxPlayers: 4,
		Location:   "Arena de teste",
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
	svc := app.NewEventService(repo, users, nil, time.Now)

	creator := createUser(t, users, domain.GenderFeminino)
	base := time.Now().Add(72 * time.Hour).Truncate(time.Second)
	mk := func(offset time.Duration, g domain.EventGender, cat domain.Category) domain.Event {
		ev, err := svc.Create(ctx, creator.ID, domain.EventInput{
			StartsAt: base.Add(offset), Category: cat, Gender: g, MaxPlayers: 4, Location: "Arena",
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
	svc := app.NewEventService(NewEventRepository(pool), users, nil, time.Now)
	acc := app.NewAccountService(users, plainHasher{}, svc)

	org := createUser(t, users, domain.GenderMasculino)
	p1 := createUser(t, users, domain.GenderMasculino)
	w1 := createUser(t, users, domain.GenderMasculino)
	w2 := createUser(t, users, domain.GenderMasculino)
	_ = users.UpdatePassword(ctx, p1.ID, "senha-p1")

	ev, err := svc.Create(ctx, org.ID, domain.EventInput{
		StartsAt: time.Now().Add(24 * time.Hour), Category: domain.CategoryC,
		Gender: domain.EventLivre, MaxPlayers: 2, Location: "Arena",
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
