package domain

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

func ptr(s string) *string { return &s }

func validEventInput() EventInput {
	return EventInput{
		StartsAt:   now.Add(48 * time.Hour),
		Category:   CategoryC,
		Gender:     EventLivre,
		MaxPlayers: 4,
		Location:   "Arena Praia Clube",
	}
}

func futureEvent(g EventGender, maxPlayers, males, females int) Event {
	return Event{
		ID: "ev-1", CreatorID: "creator", StartsAt: now.Add(time.Hour), Category: CategoryC,
		Gender: g, MaxPlayers: maxPlayers, Status: EventOpen, MaleCount: males, FemaleCount: females,
	}
}

var (
	homem  = User{ID: "u-h", Gender: GenderMasculino, Category: CategoryC}
	mulher = User{ID: "u-m", Gender: GenderFeminino, Category: CategoryC}
)

func assertFieldError(t *testing.T, err error, field string) {
	t.Helper()
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("esperava ValidationError, veio %v", err)
	}
	if _, ok := verr.Fields[field]; !ok {
		t.Fatalf("esperava erro no campo %q, campos: %v", field, verr.Fields)
	}
}

func TestEventInput_Validate_OK(t *testing.T) {
	in := validEventInput()
	in.Location = "  Arena  "
	in.Description = ptr("   ")
	if err := in.Validate(now); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if in.Location != "Arena" {
		t.Errorf("local não normalizado: %q", in.Location)
	}
	if in.Description != nil {
		t.Errorf("descrição em branco deveria virar nil")
	}
}

func TestEventInput_Validate_Errors(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*EventInput)
		field  string
	}{
		{"sem data", func(in *EventInput) { in.StartsAt = time.Time{} }, "starts_at"},
		{"data no passado", func(in *EventInput) { in.StartsAt = now.Add(-time.Minute) }, "starts_at"},
		{"data agora", func(in *EventInput) { in.StartsAt = now }, "starts_at"},
		{"categoria inválida", func(in *EventInput) { in.Category = "F" }, "category"},
		{"gênero inválido", func(in *EventInput) { in.Gender = "male" }, "gender"},
		{"1 jogador", func(in *EventInput) { in.MaxPlayers = 1 }, "max_players"},
		{"65 jogadores", func(in *EventInput) { in.MaxPlayers = 65 }, "max_players"},
		{"misto ímpar", func(in *EventInput) { in.Gender = EventMisto; in.MaxPlayers = 5 }, "max_players"},
		{"misto com 2 (uma dupla só)", func(in *EventInput) { in.Gender = EventMisto; in.MaxPlayers = 2 }, "max_players"},
		{"sem local", func(in *EventInput) { in.Location = "  " }, "location"},
		{"local longo", func(in *EventInput) { in.Location = strings.Repeat("x", 201) }, "location"},
		{"descrição longa", func(in *EventInput) { in.Description = ptr(strings.Repeat("x", 1001)) }, "description"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := validEventInput()
			tt.modify(&in)
			assertFieldError(t, in.Validate(now), tt.field)
		})
	}
}

func TestEventGender_Allows(t *testing.T) {
	tests := []struct {
		event EventGender
		user  Gender
		want  bool
	}{
		{EventMasculino, GenderMasculino, true},
		{EventMasculino, GenderFeminino, false},
		{EventFeminino, GenderFeminino, true},
		{EventFeminino, GenderMasculino, false},
		{EventMisto, GenderMasculino, true},
		{EventMisto, GenderFeminino, true},
		{EventLivre, GenderMasculino, true},
		{EventLivre, GenderFeminino, true},
		{EventLivre, "", false},
	}
	for _, tt := range tests {
		if got := tt.event.Allows(tt.user); got != tt.want {
			t.Errorf("%s.Allows(%s) = %v, esperava %v", tt.event, tt.user, got, tt.want)
		}
	}
}

func TestCheckCanJoin(t *testing.T) {
	tests := []struct {
		name  string
		event Event
		user  User
		want  error
	}{
		{"livre com vaga", futureEvent(EventLivre, 4, 1, 1), homem, nil},
		{"masculino aceita homem", futureEvent(EventMasculino, 4, 0, 0), homem, nil},
		{"masculino recusa mulher", futureEvent(EventMasculino, 4, 0, 0), mulher, ErrGenderNotAllowed},
		{"feminino recusa homem", futureEvent(EventFeminino, 4, 0, 0), homem, ErrGenderNotAllowed},
		{"lotado", futureEvent(EventLivre, 4, 2, 2), homem, ErrEventFull},
		{"misto: 3º homem em jogo de 4", futureEvent(EventMisto, 4, 2, 0), homem, ErrGenderSpotsFull},
		{"misto: mulher ainda entra", futureEvent(EventMisto, 4, 2, 0), mulher, nil},
		{"misto: 8 vagas, 3 homens, 4º entra", futureEvent(EventMisto, 8, 3, 1), homem, nil},
		{"cancelado", func() Event { e := futureEvent(EventLivre, 4, 0, 0); e.Status = EventCancelled; return e }(), homem, ErrEventCancelled},
		{"já começou", func() Event { e := futureEvent(EventLivre, 4, 0, 0); e.StartsAt = now; return e }(), homem, ErrEventStarted},
		{"categoria 2 acima", futureEvent(EventLivre, 4, 0, 0), User{Gender: GenderMasculino, Category: CategoryA}, ErrCategoryNotAllowed},
		{"categoria 2 abaixo", futureEvent(EventLivre, 4, 0, 0), User{Gender: GenderMasculino, Category: CategoryE}, ErrCategoryNotAllowed},
		{"categoria 1 abaixo", futureEvent(EventLivre, 4, 0, 0), User{Gender: GenderMasculino, Category: CategoryD}, nil},
		{"já inscrito", func() Event { e := futureEvent(EventLivre, 4, 1, 0); e.ViewerRegistered = true; return e }(), homem, ErrAlreadyRegistered},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.event.CheckCanJoin(tt.user, now); !errors.Is(err, tt.want) {
				t.Fatalf("esperava %v, veio %v", tt.want, err)
			}
		})
	}
}

func TestSpotsLeftFor_Misto(t *testing.T) {
	e := futureEvent(EventMisto, 4, 1, 2)
	if got := e.SpotsLeft(); got != 1 {
		t.Errorf("SpotsLeft = %d, esperava 1", got)
	}
	if got := e.SpotsLeftFor(GenderMasculino); got != 1 {
		t.Errorf("vagas masculinas = %d, esperava 1", got)
	}
	if got := e.SpotsLeftFor(GenderFeminino); got != 0 {
		t.Errorf("vagas femininas = %d, esperava 0", got)
	}
}

func TestCheckCanLeave(t *testing.T) {
	e := futureEvent(EventLivre, 4, 1, 0)
	if err := e.CheckCanLeave(now); !errors.Is(err, ErrNotRegistered) {
		t.Errorf("não inscrito: esperava ErrNotRegistered, veio %v", err)
	}
	e.ViewerRegistered = true
	if err := e.CheckCanLeave(now); err != nil {
		t.Errorf("inscrito: erro inesperado %v", err)
	}
	e.StartsAt = now.Add(-time.Hour)
	if err := e.CheckCanLeave(now); !errors.Is(err, ErrEventStarted) {
		t.Errorf("após início: esperava ErrEventStarted, veio %v", err)
	}
}

func TestCheckCanManage(t *testing.T) {
	e := futureEvent(EventLivre, 4, 0, 0)
	if err := e.CheckCanManage("outro", now); !errors.Is(err, ErrForbidden) {
		t.Errorf("esperava ErrForbidden, veio %v", err)
	}
	if err := e.CheckCanManage("creator", now); err != nil {
		t.Errorf("criador: erro inesperado %v", err)
	}
	e.Status = EventCancelled
	if err := e.CheckCanManage("creator", now); !errors.Is(err, ErrEventCancelled) {
		t.Errorf("esperava ErrEventCancelled, veio %v", err)
	}
}

func TestApply_KeepsParticipantsConsistent(t *testing.T) {
	tests := []struct {
		name   string
		event  Event
		modify func(*EventInput)
		field  string
	}{
		{"reduzir vagas abaixo dos inscritos", futureEvent(EventLivre, 6, 2, 2), func(in *EventInput) { in.MaxPlayers = 3 }, "max_players"},
		{"masculino com mulheres inscritas", futureEvent(EventLivre, 4, 1, 1), func(in *EventInput) { in.Gender = EventMasculino }, "gender"},
		{"feminino com homens inscritos", futureEvent(EventLivre, 4, 1, 0), func(in *EventInput) { in.Gender = EventFeminino }, "gender"},
		{"misto com 3 homens em 4 vagas", futureEvent(EventLivre, 4, 3, 0), func(in *EventInput) { in.Gender = EventMisto }, "gender"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := validEventInput()
			tt.modify(&in)
			before := tt.event
			assertFieldError(t, tt.event.Apply(in), tt.field)
			if tt.event.Gender != before.Gender || tt.event.MaxPlayers != before.MaxPlayers {
				t.Error("evento não deveria ser alterado quando a edição é inválida")
			}
		})
	}

	t.Run("edição válida", func(t *testing.T) {
		e := futureEvent(EventLivre, 4, 1, 1)
		in := validEventInput()
		in.Gender = EventMisto
		in.MaxPlayers = 8
		if err := e.Apply(in); err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if e.Gender != EventMisto || e.MaxPlayers != 8 {
			t.Errorf("edição não aplicada: %+v", e)
		}
	})
}

func TestEventFilter_Normalize(t *testing.T) {
	var f EventFilter
	if err := f.Normalize(now); err != nil {
		t.Fatal(err)
	}
	if !f.From.Equal(now) || !f.To.Equal(now.Add(DefaultListRange)) {
		t.Errorf("padrões errados: %v → %v", f.From, f.To)
	}

	f = EventFilter{From: now, To: now.Add(-time.Hour)}
	assertFieldError(t, f.Normalize(now), "to")

	f = EventFilter{From: now, To: now.Add(MaxListRange + time.Hour)}
	assertFieldError(t, f.Normalize(now), "to")

	f = EventFilter{Gender: "x"}
	assertFieldError(t, f.Normalize(now), "gender")
}

func TestCategory_CanPlayIn(t *testing.T) {
	tests := []struct {
		player, event Category
		want          bool
	}{
		{CategoryC, CategoryC, true},
		{CategoryC, CategoryB, true},
		{CategoryC, CategoryD, true},
		{CategoryC, CategoryA, false},
		{CategoryC, CategoryE, false},
		{CategoryA, CategoryA, true},
		{CategoryA, CategoryB, true},
		{CategoryE, CategoryD, true},
		{CategoryE, CategoryC, false},
		{"X", CategoryC, false},
	}
	for _, tt := range tests {
		if got := tt.player.CanPlayIn(tt.event); got != tt.want {
			t.Errorf("jogador %s em evento %s = %v, esperava %v", tt.player, tt.event, got, tt.want)
		}
	}
}

func TestCategory_AllowedPlayers(t *testing.T) {
	cases := map[Category]string{
		CategoryA: "[A B]",
		CategoryC: "[B C D]",
		CategoryE: "[D E]",
	}
	for event, want := range cases {
		if got := fmt.Sprint(event.AllowedPlayers()); got != want {
			t.Errorf("evento %s: %s, esperava %s", event, got, want)
		}
	}
}

func TestApply_CategoryMustFitParticipants(t *testing.T) {
	e := futureEvent(EventLivre, 4, 2, 0)
	e.ParticipantCategories = []Category{CategoryC, CategoryD}

	in := validEventInput()
	in.Category = CategoryB // D não joga em B
	assertFieldError(t, e.Apply(in), "category")

	in.Category = CategoryD // C e D jogam em D
	if err := e.Apply(in); err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
}
