package domain

import (
	"errors"
	"testing"
	"time"
)

func TestHasControlChars(t *testing.T) {
	tests := []struct {
		s         string
		multiline bool
		want      bool
	}{
		{"Arena Praia Clube", false, false},
		{"Ação, João & Cia — 2ª quadra", false, false},
		{"a\x00b", false, true},
		{"a\x00b", true, true}, // nulo nunca é aceito
		{"linha 1\nlinha 2", false, true},
		{"linha 1\nlinha 2\r\n\tfim", true, false},
		{"bell\x07", true, true},
		{"del\x7f", false, true},
		{"c1\u0085", false, true},
	}
	for _, tt := range tests {
		if got := HasControlChars(tt.s, tt.multiline); got != tt.want {
			t.Errorf("HasControlChars(%q, %v) = %v, esperado %v", tt.s, tt.multiline, got, tt.want)
		}
	}
}

func fieldErr(t *testing.T, err error, field string) {
	t.Helper()
	var verr *ValidationError
	if !errors.As(err, &verr) || verr.Fields[field] != invalidTextMsg {
		t.Errorf("esperava erro em %q (%s), veio %v", field, invalidTextMsg, err)
	}
}

// Regressão: o caractere nulo chegava ao PostgreSQL e virava erro 500.
func TestTextFields_RejectControlChars(t *testing.T) {
	now := time.Now()
	u := NewUserInput{Name: "Ana\x00", Email: "ana@example.com", Password: "senhaforte", Gender: GenderFeminino, Category: CategoryC}
	fieldErr(t, u.Validate(), "name")

	if _, err := (User{Name: "Ana"}).WithUpdate(UserUpdate{Name: ptr("A\x00")}); err == nil {
		t.Error("edição de perfil com nulo deveria falhar")
	}

	base := func() EventInput {
		return EventInput{StartsAt: now.Add(time.Hour), Category: CategoryC, Gender: EventLivre, MaxPlayers: 4, Location: "Arena"}
	}
	in := base()
	in.Location = "Arena\x00"
	fieldErr(t, in.Validate(now), "location")

	in = base()
	in.Description = ptr("trazer bolas\x00")
	fieldErr(t, in.Validate(now), "description")

	in = base()
	in.Description = ptr("trazer bolas\nchegar 15 min antes")
	if err := in.Validate(now); err != nil {
		t.Errorf("descrição com quebra de linha deveria ser aceita: %v", err)
	}

	st := NewEventState(Event{CreatorID: "u1", StartsAt: now.Add(time.Hour), Status: EventOpen, MaxPlayers: 4, Gender: EventLivre}, nil, nil)
	_, err := st.Cancel("u1", ptr("chuva\x00"), now)
	fieldErr(t, err, "reason")
}
