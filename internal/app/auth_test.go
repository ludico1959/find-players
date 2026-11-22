package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"find-players/internal/domain"
)

// --- fakes das portas (sem banco, sem bcrypt, sem JWT) ---

type fakeUserRepo struct {
	byID   map[string]domain.User
	nextID int
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{byID: map[string]domain.User{}}
}

func (r *fakeUserRepo) Create(_ context.Context, u *domain.User) error {
	for _, existing := range r.byID {
		if existing.Email == u.Email {
			return domain.ErrEmailTaken
		}
	}
	r.nextID++
	u.ID = fmt.Sprintf("user-%d", r.nextID)
	u.CreatedAt = time.Now()
	r.byID[u.ID] = *u
	return nil
}

func (r *fakeUserRepo) FindByEmail(_ context.Context, email string) (domain.User, error) {
	for _, u := range r.byID {
		if u.Email == email {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func (r *fakeUserRepo) FindByID(_ context.Context, id string) (domain.User, error) {
	u, ok := r.byID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

func (r *fakeUserRepo) Update(_ context.Context, u domain.User) error {
	old, ok := r.byID[u.ID]
	if !ok {
		return domain.ErrNotFound
	}
	old.Name, old.Gender, old.Category = u.Name, u.Gender, u.Category
	r.byID[u.ID] = old
	return nil
}

func (r *fakeUserRepo) UpdatePassword(_ context.Context, id, hash string, changedAt time.Time) error {
	u, ok := r.byID[id]
	if !ok {
		return domain.ErrNotFound
	}
	u.PasswordHash = hash
	u.PasswordChangedAt = changedAt
	r.byID[id] = u
	return nil
}

// Anonymize no fake simplesmente remove o usuário (FindByID passa a retornar ErrNotFound).
func (r *fakeUserRepo) Anonymize(_ context.Context, id string) error {
	if _, ok := r.byID[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.byID, id)
	return nil
}

type fakeHasher struct{ compareCalls int }

func (h *fakeHasher) Hash(p string) (string, error) { return "hash:" + p, nil }
func (h *fakeHasher) Compare(hash, p string) error {
	h.compareCalls++
	if hash != "hash:"+p {
		return errors.New("mismatch")
	}
	return nil
}

// fakeTokens emite "token:<id>"; Parse considera o token emitido agora.
type fakeTokens struct{}

func (fakeTokens) Issue(id string) (string, error) { return "token:" + id, nil }
func (fakeTokens) Parse(tok string) (string, time.Time, error) {
	if len(tok) > 6 && tok[:6] == "token:" {
		return tok[6:], time.Now(), nil
	}
	return "", time.Time{}, domain.ErrUnauthorized
}

func newService(t *testing.T) (*AuthService, *fakeUserRepo, *fakeHasher) {
	t.Helper()
	repo, hasher := newFakeUserRepo(), &fakeHasher{}
	svc, err := NewAuthService(repo, hasher, fakeTokens{})
	if err != nil {
		t.Fatal(err)
	}
	return svc, repo, hasher
}

func registerInput() domain.NewUserInput {
	return domain.NewUserInput{
		Name:     "Bruno",
		Email:    "Bruno@Example.com",
		Password: "senhaforte",
		Gender:   domain.GenderMasculino,
		Category: domain.CategoryB,
	}
}

// --- testes ---

func TestRegister_Success(t *testing.T) {
	svc, repo, _ := newService(t)

	res, err := svc.Register(context.Background(), registerInput())
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if res.User.ID == "" || res.Token != "token:"+res.User.ID {
		t.Errorf("usuário/token inesperados: %+v", res)
	}
	stored := repo.byID[res.User.ID]
	if stored.Email != "bruno@example.com" {
		t.Errorf("email deveria ser salvo normalizado, veio %q", stored.Email)
	}
	if stored.PasswordHash != "hash:senhaforte" {
		t.Errorf("senha deveria ser salva como hash, veio %q", stored.PasswordHash)
	}
}

func TestRegister_InvalidInput_DoesNotPersist(t *testing.T) {
	svc, repo, _ := newService(t)
	in := registerInput()
	in.Password = "123"

	_, err := svc.Register(context.Background(), in)
	var verr *domain.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("esperava ValidationError, veio %v", err)
	}
	if len(repo.byID) != 0 {
		t.Error("usuário inválido não deveria ser salvo")
	}
}

func TestRegister_DuplicateEmail(t *testing.T) {
	svc, _, _ := newService(t)
	if _, err := svc.Register(context.Background(), registerInput()); err != nil {
		t.Fatal(err)
	}

	in := registerInput()
	in.Email = "  BRUNO@example.COM " // mesmo email com outra caixa/espaços
	_, err := svc.Register(context.Background(), in)
	if !errors.Is(err, domain.ErrEmailTaken) {
		t.Fatalf("esperava ErrEmailTaken, veio %v", err)
	}
}

func TestLogin(t *testing.T) {
	svc, _, _ := newService(t)
	reg, err := svc.Register(context.Background(), registerInput())
	if err != nil {
		t.Fatal(err)
	}

	t.Run("sucesso com email em outra caixa", func(t *testing.T) {
		res, err := svc.Login(context.Background(), " BRUNO@example.com", "senhaforte")
		if err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if res.User.ID != reg.User.ID {
			t.Errorf("usuário errado: %s", res.User.ID)
		}
	})

	t.Run("senha errada", func(t *testing.T) {
		_, err := svc.Login(context.Background(), "bruno@example.com", "errada123")
		if !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("esperava ErrInvalidCredentials, veio %v", err)
		}
	})
}

func TestLogin_UnknownEmail_SameErrorAndStillComparesHash(t *testing.T) {
	svc, _, hasher := newService(t)

	_, err := svc.Login(context.Background(), "ninguem@example.com", "qualquer")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("esperava ErrInvalidCredentials, veio %v", err)
	}
	if hasher.compareCalls != 1 {
		t.Errorf("deveria comparar com hash fictício para evitar ataque de tempo; chamadas: %d", hasher.compareCalls)
	}
}

func TestAuthenticate(t *testing.T) {
	svc, repo, _ := newService(t)
	ctx := context.Background()
	reg, _ := svc.Register(ctx, registerInput())

	if id, err := svc.Authenticate(ctx, reg.Token); err != nil || id != reg.User.ID {
		t.Errorf("esperava %s, veio %q, %v", reg.User.ID, id, err)
	}
	if _, err := svc.Authenticate(ctx, "lixo"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("token inválido: esperava ErrUnauthorized, veio %v", err)
	}

	// Token ainda válido, mas a conta foi excluída.
	_ = repo.Anonymize(ctx, reg.User.ID)
	if _, err := svc.Authenticate(ctx, reg.Token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("conta excluída: esperava ErrUnauthorized, veio %v", err)
	}
}

// noLookupRepo falha o teste se o email chegar ao repositório.
type noLookupRepo struct {
	*fakeUserRepo
	t *testing.T
}

func (r noLookupRepo) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	r.t.Errorf("email com caractere de controle não deveria ir ao banco: %q", email)
	return r.fakeUserRepo.FindByEmail(ctx, email)
}

// Regressão: email com caractere nulo no login chegava ao PostgreSQL e virava erro 500.
func TestLogin_ControlCharsInEmail_InvalidCredentialsWithoutLookup(t *testing.T) {
	hasher := &fakeHasher{}
	svc, err := NewAuthService(noLookupRepo{newFakeUserRepo(), t}, hasher, fakeTokens{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(context.Background(), "ana\x00@example.com", "senhaforte"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("esperava ErrInvalidCredentials, veio %v", err)
	}
	if hasher.compareCalls != 1 {
		t.Errorf("deveria comparar com o hash fictício (mesmo tempo de resposta); chamadas: %d", hasher.compareCalls)
	}
}
