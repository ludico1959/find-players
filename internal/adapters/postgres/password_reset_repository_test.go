package postgres

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"find-players/internal/domain"
)

func TestIntegration_PasswordResets(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	users := NewUserRepository(pool)
	repo := NewPasswordResetRepository(pool)
	u := createUser(t, users, domain.GenderFeminino)

	if _, err := repo.Find(ctx, u.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("sem pedido: esperava ErrNotFound, veio %v", err)
	}
	now := time.Now().Truncate(time.Microsecond)
	p := domain.PasswordReset{UserID: u.ID, CodeHash: "h1", ExpiresAt: now.Add(15 * time.Minute), CreatedAt: now}
	if err := repo.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UseAttempt(ctx, u.ID, 5); err != nil {
		t.Fatal(err)
	}

	// Novo pedido substitui o anterior e zera as tentativas.
	p.CodeHash = "h2"
	if err := repo.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Find(ctx, u.ID)
	if err != nil || got.CodeHash != "h2" || got.Attempts != 0 || !got.ExpiresAt.Equal(p.ExpiresAt) {
		t.Fatalf("pedido salvo: %+v, %v", got, err)
	}

	// 20 tentativas simultâneas: exatamente 5 são contadas, nunca mais.
	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := repo.UseAttempt(ctx, u.ID, domain.ResetMaxAttempts); err == nil {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != domain.ResetMaxAttempts {
		t.Errorf("tentativas aceitas em paralelo: %d, esperado %d", ok.Load(), domain.ResetMaxAttempts)
	}

	if err := repo.Delete(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Find(ctx, u.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("depois de Delete: %v", err)
	}

	// Excluir a conta remove o pedido pendente.
	_ = repo.Save(ctx, p)
	if err := users.Anonymize(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Find(ctx, u.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("pedido de conta excluída deveria sumir: %v", err)
	}
}

func TestIntegration_PasswordChangedAt(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	users := NewUserRepository(pool)
	u := createUser(t, users, domain.GenderMasculino)

	got, _ := users.FindByID(ctx, u.ID)
	if !got.PasswordChangedAt.IsZero() {
		t.Errorf("usuário novo não trocou a senha: %v", got.PasswordChangedAt)
	}
	changed := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
	if err := users.UpdatePassword(ctx, u.ID, "novo-hash", changed); err != nil {
		t.Fatal(err)
	}
	got, _ = users.FindByEmail(ctx, u.Email)
	if got.PasswordHash != "novo-hash" || !got.PasswordChangedAt.Equal(changed) {
		t.Errorf("hash/data: %q %v (esperado %v)", got.PasswordHash, got.PasswordChangedAt, changed)
	}
}
