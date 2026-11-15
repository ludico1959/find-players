package postgres

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"find-players/internal/domain"
)

func TestIntegration_PushTokens(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	users := NewUserRepository(pool)
	repo := NewPushTokenRepository(pool)

	mk := func(g domain.Gender, c domain.Category) (domain.User, string) {
		u := createUser(t, users, g)
		_, _ = pool.Exec(ctx, `UPDATE users SET category = $2 WHERE id = $1`, u.ID, c)
		tok := fmt.Sprintf("ExponentPushToken[it-%d]", time.Now().UnixNano())
		if err := repo.Save(ctx, u.ID, tok); err != nil {
			t.Fatal(err)
		}
		return u, tok
	}
	creator, tCreator := mk(domain.GenderFeminino, domain.CategoryC)
	_, tFemB := mk(domain.GenderFeminino, domain.CategoryB)
	_, tFemA := mk(domain.GenderFeminino, domain.CategoryA) // fora da faixa de um evento C
	_, tMasC := mk(domain.GenderMasculino, domain.CategoryC)

	// Evento feminino C: só mulheres B/C/D, sem a criadora.
	ev := domain.Event{CreatorID: creator.ID, Gender: domain.EventFeminino, Category: domain.CategoryC}
	got, err := repo.TokensForAudience(ctx, ev.Audience())
	if err != nil {
		t.Fatal(err)
	}
	has := func(tok string) bool { return slices.Contains(got, tok) }
	if !has(tFemB) || has(tFemA) || has(tMasC) || has(tCreator) {
		t.Errorf("público errado: femB=%v femA=%v masC=%v criadora=%v", has(tFemB), has(tFemA), has(tMasC), has(tCreator))
	}

	// Mesmo aparelho logado em outra conta: o token muda de dono.
	other := createUser(t, users, domain.GenderMasculino)
	if err := repo.Save(ctx, other.ID, tCreator); err != nil {
		t.Fatal(err)
	}
	if toks, _ := repo.TokensForUsers(ctx, []string{creator.ID}); len(toks) != 0 {
		t.Errorf("token deveria ter saído da conta anterior: %v", toks)
	}
	if toks, _ := repo.TokensForUsers(ctx, []string{other.ID}); fmt.Sprint(toks) != fmt.Sprint([]string{tCreator}) {
		t.Errorf("token deveria estar na nova conta: %v", toks)
	}

	if err := repo.DeleteTokens(ctx, []string{tCreator}); err != nil {
		t.Fatal(err)
	}
	if toks, _ := repo.TokensForUsers(ctx, []string{other.ID}); len(toks) != 0 {
		t.Errorf("token inválido deveria ter sido removido: %v", toks)
	}
}
