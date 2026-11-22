package app

import (
	"context"
	"errors"
	"regexp"
	"sync"
	"testing"
	"time"

	"find-players/internal/domain"
)

type fakeResetRepo struct {
	mu   sync.Mutex
	byID map[string]domain.PasswordReset
}

func (r *fakeResetRepo) Find(_ context.Context, id string) (domain.PasswordReset, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.byID[id]
	if !ok {
		return domain.PasswordReset{}, domain.ErrNotFound
	}
	return p, nil
}

func (r *fakeResetRepo) Save(_ context.Context, p domain.PasswordReset) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p.Attempts = 0
	r.byID[p.UserID] = p
	return nil
}

func (r *fakeResetRepo) UseAttempt(_ context.Context, id string, max int) (domain.PasswordReset, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.byID[id]
	if !ok || p.Attempts >= max {
		return domain.PasswordReset{}, domain.ErrNotFound
	}
	p.Attempts++
	r.byID[id] = p
	return p, nil
}

func (r *fakeResetRepo) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byID, id)
	return nil
}

type fakeMailer struct {
	sent []domain.Email
	err  error
}

func (m *fakeMailer) Send(_ context.Context, msg domain.Email) error {
	if m.err != nil {
		return m.err
	}
	m.sent = append(m.sent, msg)
	return nil
}

var codeRe = regexp.MustCompile(`\b\d{6}\b`)

type resetFixture struct {
	svc    *PasswordResetService
	auth   *AuthService
	users  *fakeUserRepo
	resets *fakeResetRepo
	mailer *fakeMailer
	now    *time.Time
	user   domain.User
}

func newResetFixture(t *testing.T) resetFixture {
	t.Helper()
	users, hasher := newFakeUserRepo(), &fakeHasher{}
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	f := resetFixture{users: users, resets: &fakeResetRepo{byID: map[string]domain.PasswordReset{}}, mailer: &fakeMailer{}, now: &now}
	f.svc = NewPasswordResetService(users, f.resets, f.mailer, hasher, fakeTokens{}, func() time.Time { return *f.now })
	auth, err := NewAuthService(users, hasher, fakeTokens{})
	if err != nil {
		t.Fatal(err)
	}
	f.auth = auth
	res, err := auth.Register(context.Background(), registerInput())
	if err != nil {
		t.Fatal(err)
	}
	f.user = res.User
	return f
}

// lastCode extrai o código do último email enviado.
func (f resetFixture) lastCode(t *testing.T) string {
	t.Helper()
	if len(f.mailer.sent) == 0 {
		t.Fatal("nenhum email enviado")
	}
	code := codeRe.FindString(f.mailer.sent[len(f.mailer.sent)-1].Body)
	if code == "" {
		t.Fatal("email sem código")
	}
	return code
}

func TestRequestPasswordReset_UnknownEmailIsSilent(t *testing.T) {
	f := newResetFixture(t)
	for _, email := range []string{"ninguem@example.com", "", "a\x00@example.com"} {
		if err := f.svc.RequestPasswordReset(context.Background(), email); err != nil {
			t.Errorf("%q: deveria responder igual a um email cadastrado, veio %v", email, err)
		}
	}
	if len(f.mailer.sent) != 0 {
		t.Errorf("não deveria enviar email: %+v", f.mailer.sent)
	}
}

func TestRequestPasswordReset_SendsCodeAndStoresOnlyHash(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	if err := f.svc.RequestPasswordReset(ctx, "  BRUNO@example.com "); err != nil {
		t.Fatal(err)
	}
	code := f.lastCode(t)
	if f.mailer.sent[0].To != f.user.Email {
		t.Errorf("destinatário: %s", f.mailer.sent[0].To)
	}
	p := f.resets.byID[f.user.ID]
	if p.CodeHash == "" || p.CodeHash == code || p.CodeHash != hashResetCode(code) {
		t.Errorf("o banco deve guardar só o hash do código: %+v", p)
	}
	if !p.ExpiresAt.Equal(f.now.Add(domain.ResetCodeTTL)) {
		t.Errorf("validade: %v", p.ExpiresAt)
	}

	// Pedido repetido logo em seguida: não envia de novo e mantém o código.
	_ = f.svc.RequestPasswordReset(ctx, f.user.Email)
	if len(f.mailer.sent) != 1 || f.resets.byID[f.user.ID].CodeHash != p.CodeHash {
		t.Error("pedido dentro do intervalo de reenvio não deveria gerar novo código")
	}
	// Depois do intervalo, um código novo substitui o anterior.
	*f.now = f.now.Add(domain.ResetResendCooldown)
	_ = f.svc.RequestPasswordReset(ctx, f.user.Email)
	if len(f.mailer.sent) != 2 {
		t.Error("deveria reenviar depois do intervalo")
	}
}

func TestRequestPasswordReset_MailFailure(t *testing.T) {
	f := newResetFixture(t)
	f.mailer.err = errors.New("smtp fora do ar")
	if err := f.svc.RequestPasswordReset(context.Background(), f.user.Email); err == nil {
		t.Error("falha no envio deve virar erro (500), não sucesso silencioso")
	}
}

func TestResetPassword_Success(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	_ = f.svc.RequestPasswordReset(ctx, f.user.Email)

	res, err := f.svc.ResetPassword(ctx, f.user.Email, f.lastCode(t), "senhanova1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Token == "" || res.User.ID != f.user.ID {
		t.Errorf("deveria autenticar o usuário: %+v", res)
	}
	if _, err := f.auth.Login(ctx, f.user.Email, "senhanova1"); err != nil {
		t.Errorf("login com a senha nova: %v", err)
	}
	if _, err := f.auth.Login(ctx, f.user.Email, "senhaforte"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("a senha antiga não pode mais valer: %v", err)
	}
	if _, ok := f.resets.byID[f.user.ID]; ok {
		t.Error("o código deve ser descartado depois do uso")
	}
	if !f.users.byID[f.user.ID].PasswordChangedAt.Equal(*f.now) {
		t.Error("deveria registrar a data da troca (revoga tokens antigos)")
	}
}

func TestResetPassword_Failures(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	_ = f.svc.RequestPasswordReset(ctx, f.user.Email)
	code := f.lastCode(t)
	wrong := "000000"
	if wrong == code {
		wrong = "111111"
	}

	var verr *domain.ValidationError
	if _, err := f.svc.ResetPassword(ctx, f.user.Email, code, "curta"); !errors.As(err, &verr) {
		t.Errorf("senha nova curta → 422, veio %v", err)
	}
	if f.resets.byID[f.user.ID].Attempts != 0 {
		t.Error("senha inválida não deveria gastar tentativa")
	}
	for _, tc := range []struct{ name, email, code string }{
		{"email desconhecido", "ninguem@example.com", code},
		{"formato inválido", f.user.Email, "12ab56"},
		{"código errado", f.user.Email, wrong},
	} {
		if _, err := f.svc.ResetPassword(ctx, tc.email, tc.code, "senhanova1"); !errors.Is(err, domain.ErrInvalidResetCode) {
			t.Errorf("%s: esperava ErrInvalidResetCode, veio %v", tc.name, err)
		}
	}

	// Esgota as tentativas: depois disso nem o código certo vale.
	for i := f.resets.byID[f.user.ID].Attempts; i < domain.ResetMaxAttempts; i++ {
		_, _ = f.svc.ResetPassword(ctx, f.user.Email, wrong, "senhanova1")
	}
	if _, err := f.svc.ResetPassword(ctx, f.user.Email, code, "senhanova1"); !errors.Is(err, domain.ErrInvalidResetCode) {
		t.Errorf("após %d tentativas o código deveria ser invalidado, veio %v", domain.ResetMaxAttempts, err)
	}
}

func TestResetPassword_Expired(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	_ = f.svc.RequestPasswordReset(ctx, f.user.Email)
	code := f.lastCode(t)
	*f.now = f.now.Add(domain.ResetCodeTTL)
	if _, err := f.svc.ResetPassword(ctx, f.user.Email, code, "senhanova1"); !errors.Is(err, domain.ErrInvalidResetCode) {
		t.Errorf("código vencido deveria ser recusado, veio %v", err)
	}
}

// revokingTokens emite tokens com data de emissão controlada pelo teste.
type revokingTokens struct{ issuedAt time.Time }

func (revokingTokens) Issue(id string) (string, error) { return "token:" + id, nil }
func (r revokingTokens) Parse(tok string) (string, time.Time, error) {
	return tok[len("token:"):], r.issuedAt, nil
}

func TestAuthenticate_TokenIssuedBeforePasswordChangeIsRevoked(t *testing.T) {
	users := newFakeUserRepo()
	u := domain.User{Email: "a@example.com"}
	_ = users.Create(context.Background(), &u)
	changed := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	_ = users.UpdatePassword(context.Background(), u.ID, "hash:x", changed)

	for _, tc := range []struct {
		issued time.Time
		ok     bool
	}{{changed.Add(-time.Second), false}, {changed, true}, {changed.Add(time.Hour), true}} {
		svc, _ := NewAuthService(users, &fakeHasher{}, revokingTokens{tc.issued})
		_, err := svc.Authenticate(context.Background(), "token:"+u.ID)
		if (err == nil) != tc.ok {
			t.Errorf("token emitido em %v: err=%v, esperado ok=%v", tc.issued, err, tc.ok)
		}
		if err != nil && !errors.Is(err, domain.ErrUnauthorized) {
			t.Errorf("revogado deve ser ErrUnauthorized (401): %v", err)
		}
	}
}
