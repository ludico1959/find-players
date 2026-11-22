package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPasswordReset_ExpiryAndCooldown(t *testing.T) {
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	p := PasswordReset{CreatedAt: now, ExpiresAt: now.Add(ResetCodeTTL)}
	if p.Expired(now.Add(ResetCodeTTL-time.Second)) || !p.Expired(now.Add(ResetCodeTTL)) {
		t.Error("o código vale por exatamente ResetCodeTTL")
	}
	if !p.RecentlySent(now.Add(30*time.Second)) || p.RecentlySent(now.Add(ResetResendCooldown)) {
		t.Error("reenvio só depois de ResetResendCooldown")
	}
}

func TestValidResetCodeFormat(t *testing.T) {
	for code, want := range map[string]bool{"012345": true, "12345": false, "1234567": false, "12a456": false, "١٢٣٤٥٦": false, "": false} {
		if got := ValidResetCodeFormat(code); got != want {
			t.Errorf("ValidResetCodeFormat(%q) = %v", code, got)
		}
	}
}

func TestPasswordResetEmail_ContainsCode(t *testing.T) {
	m := PasswordResetEmail(User{Name: "Ana", Email: "ana@example.com"}, "042517")
	if m.To != "ana@example.com" || !strings.Contains(m.Body, "042517") || !strings.Contains(m.Body, "Ana") {
		t.Errorf("email inesperado: %+v", m)
	}
}

func TestUser_TokenRevoked(t *testing.T) {
	changed := time.Date(2026, 11, 22, 10, 0, 0, 700_000_000, time.UTC) // 10:00:00.7
	u := User{PasswordChangedAt: changed}
	if !u.TokenRevoked(changed.Add(-time.Second)) {
		t.Error("token emitido antes da troca deveria estar revogado")
	}
	// O iat do JWT perde a fração de segundo: o token emitido logo após a troca vira 10:00:00.
	if u.TokenRevoked(changed.Truncate(time.Second)) {
		t.Error("token emitido no mesmo segundo da troca (o novo) deveria valer")
	}
	if (User{}).TokenRevoked(time.Unix(0, 0)) {
		t.Error("quem nunca trocou a senha não tem tokens revogados")
	}
}

func TestEventFilter_RestrictTo(t *testing.T) {
	var f EventFilter
	f.RestrictTo(User{Gender: GenderFeminino, Category: CategoryA})
	if want := []EventGender{EventFeminino, EventMisto, EventLivre}; !slices.Equal(f.Genders, want) {
		t.Errorf("gêneros: %v, esperado %v", f.Genders, want)
	}
	if want := []Category{CategoryA, CategoryB}; !slices.Equal(f.Categories, want) {
		t.Errorf("categorias: %v, esperado %v", f.Categories, want)
	}
	f.RestrictTo(User{Gender: GenderMasculino, Category: CategoryC})
	if want := []Category{CategoryB, CategoryC, CategoryD}; !slices.Equal(f.Categories, want) {
		t.Errorf("categorias de C: %v, esperado %v", f.Categories, want)
	}
	if slices.Contains(f.Genders, EventFeminino) {
		t.Error("jogador masculino não pode ver eventos femininos como elegíveis")
	}
}

func TestEventFilter_Query(t *testing.T) {
	now := time.Now()
	f := EventFilter{Query: "  Arena Praça  "}
	if err := f.Normalize(now); err != nil || f.Query != "Arena Praça" {
		t.Errorf("busca deveria ser aparada: %q, %v", f.Query, err)
	}
	for _, q := range []string{strings.Repeat("a", QueryMaxLength+1), "a\x00"} {
		f := EventFilter{Query: q}
		var verr *ValidationError
		if err := f.Normalize(now); !errors.As(err, &verr) || verr.Fields["q"] == "" {
			t.Errorf("busca %q deveria ser recusada, veio %v", q[:3], err)
		}
	}
}
