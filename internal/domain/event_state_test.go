package domain

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func player(id string, g Gender, c Category) Participant {
	return Participant{UserID: id, Name: id, Gender: g, Category: c}
}

func waiting(id string, g Gender, c Category) WaitlistEntry {
	return WaitlistEntry{UserID: id, Name: id, Gender: g, Category: c}
}

func userOf(id string, g Gender, c Category) User {
	return User{ID: id, Name: id, Gender: g, Category: c}
}

// state cria um evento futuro (daqui a 1 dia) com inscritos e fila.
func state(g EventGender, max int, ps []Participant, wl []WaitlistEntry) *EventState {
	ev := Event{ID: "ev", CreatorID: "org", StartsAt: now.Add(24 * time.Hour), Category: CategoryC,
		Gender: g, MaxPlayers: max, Status: EventOpen}
	return NewEventState(ev, ps, wl)
}

func TestEventState_JoinDuplicate(t *testing.T) {
	s := state(EventLivre, 4, []Participant{player("a", GenderMasculino, CategoryC)}, nil)
	if _, err := s.Join(userOf("a", GenderMasculino, CategoryC), now); !errors.Is(err, ErrAlreadyRegistered) {
		t.Fatalf("esperava ErrAlreadyRegistered, veio %v", err)
	}
}

func TestEventState_JoinWaitlist(t *testing.T) {
	full := []Participant{player("a", GenderMasculino, CategoryC), player("b", GenderMasculino, CategoryC)}

	t.Run("com vaga: deve se inscrever direto", func(t *testing.T) {
		s := state(EventLivre, 4, full, nil)
		if _, err := s.JoinWaitlist(userOf("x", GenderMasculino, CategoryC), now); !errors.Is(err, ErrEventHasSpots) {
			t.Fatalf("esperava ErrEventHasSpots, veio %v", err)
		}
	})
	t.Run("lotado: entra na fila", func(t *testing.T) {
		s := state(EventLivre, 2, full, nil)
		m, err := s.JoinWaitlist(userOf("x", GenderMasculino, CategoryC), now)
		if err != nil || fmt.Sprint(m.AddWaitlist) != "[x]" {
			t.Fatalf("esperava entrar na fila: %+v, %v", m, err)
		}
	})
	t.Run("misto sem vaga para o gênero: entra na fila", func(t *testing.T) {
		s := state(EventMisto, 4, full, nil) // 2 homens em 4 vagas
		if _, err := s.JoinWaitlist(userOf("x", GenderMasculino, CategoryC), now); err != nil {
			t.Fatalf("homem deveria poder entrar na fila: %v", err)
		}
		if _, err := s.JoinWaitlist(userOf("y", GenderFeminino, CategoryC), now); !errors.Is(err, ErrEventHasSpots) {
			t.Fatalf("mulher tem vaga: esperava ErrEventHasSpots, veio %v", err)
		}
	})
	t.Run("inelegível não entra na fila", func(t *testing.T) {
		s := state(EventLivre, 2, full, nil)
		if _, err := s.JoinWaitlist(userOf("x", GenderMasculino, CategoryA), now); !errors.Is(err, ErrCategoryNotAllowed) {
			t.Fatalf("esperava ErrCategoryNotAllowed, veio %v", err)
		}
	})
	t.Run("duplicado", func(t *testing.T) {
		s := state(EventLivre, 2, full, []WaitlistEntry{waiting("x", GenderMasculino, CategoryC)})
		if _, err := s.JoinWaitlist(userOf("x", GenderMasculino, CategoryC), now); !errors.Is(err, ErrAlreadyWaitlisted) {
			t.Fatalf("esperava ErrAlreadyWaitlisted, veio %v", err)
		}
	})
}

func TestEventState_LeaveDeadline(t *testing.T) {
	ps := []Participant{player("a", GenderMasculino, CategoryC)}

	s := state(EventLivre, 4, ps, nil)
	s.Event.StartsAt = now.Add(2*time.Hour + time.Minute)
	if _, err := s.Leave("a", now); err != nil {
		t.Errorf("2h01 antes: deveria poder sair, veio %v", err)
	}

	s = state(EventLivre, 4, ps, nil)
	s.Event.StartsAt = now.Add(2 * time.Hour)
	if _, err := s.Leave("a", now); !errors.Is(err, ErrLeaveDeadline) {
		t.Errorf("exatamente 2h antes: esperava ErrLeaveDeadline, veio %v", err)
	}

	s = state(EventLivre, 4, ps, nil)
	s.Event.StartsAt = now.Add(30 * time.Minute)
	if _, err := s.ForceLeave("a", now); err != nil {
		t.Errorf("ForceLeave (exclusão de conta) ignora o prazo: %v", err)
	}
	if _, err := s.Leave("zz", now); !errors.Is(err, ErrNotRegistered) {
		t.Errorf("não inscrito: esperava ErrNotRegistered, veio %v", err)
	}
}

func TestEventState_LeavePromotesWaitlistInOrder(t *testing.T) {
	ps := []Participant{player("a", GenderMasculino, CategoryC), player("b", GenderMasculino, CategoryC)}
	wl := []WaitlistEntry{waiting("w1", GenderMasculino, CategoryC), waiting("w2", GenderMasculino, CategoryC)}
	s := state(EventLivre, 2, ps, wl)

	m, err := s.Leave("a", now)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(m.RemoveRegistrations) != "[a]" || fmt.Sprint(m.AddRegistrations) != "[w1]" ||
		fmt.Sprint(m.RemoveWaitlist) != "[w1]" || len(m.Promoted) != 1 {
		t.Fatalf("mutation inesperada: %+v", m)
	}
	if s.Event.Registered() != 2 || s.Event.WaitlistCount != 1 {
		t.Errorf("contagens: inscritos=%d fila=%d", s.Event.Registered(), s.Event.WaitlistCount)
	}
}

func TestEventState_MistoPromotionSkipsWrongGender(t *testing.T) {
	// Misto de 4 lotado (2+2). Fila: 2 homens e depois 1 mulher. Sai uma mulher:
	// a vaga é feminina, então a mulher (3ª da fila) entra e os homens continuam esperando.
	ps := []Participant{
		player("h1", GenderMasculino, CategoryC), player("h2", GenderMasculino, CategoryC),
		player("m1", GenderFeminino, CategoryC), player("m2", GenderFeminino, CategoryC),
	}
	wl := []WaitlistEntry{
		waiting("wh1", GenderMasculino, CategoryC), waiting("wh2", GenderMasculino, CategoryC),
		waiting("wm1", GenderFeminino, CategoryC),
	}
	s := state(EventMisto, 4, ps, wl)

	m, err := s.Leave("m1", now)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(m.AddRegistrations) != "[wm1]" {
		t.Fatalf("deveria promover a mulher da fila, promoveu %v", m.AddRegistrations)
	}
	if len(s.Waitlist) != 2 || s.Waitlist[0].UserID != "wh1" {
		t.Errorf("homens deveriam continuar na fila em ordem: %+v", s.Waitlist)
	}
}

func TestEventState_EditMorePlayersPromotesSeveral(t *testing.T) {
	ps := []Participant{player("a", GenderMasculino, CategoryC), player("b", GenderMasculino, CategoryC)}
	wl := []WaitlistEntry{
		waiting("w1", GenderMasculino, CategoryC), waiting("w2", GenderMasculino, CategoryC),
		waiting("w3", GenderMasculino, CategoryC),
	}
	s := state(EventLivre, 2, ps, wl)

	in := validEventInput()
	in.MaxPlayers = 4
	m, err := s.Edit("org", in, now)
	if err != nil {
		t.Fatal(err)
	}
	if !m.UpdateEvent || fmt.Sprint(m.AddRegistrations) != "[w1 w2]" {
		t.Fatalf("deveria promover w1 e w2: %+v", m)
	}
}

func TestEventState_Remove(t *testing.T) {
	ps := []Participant{player("a", GenderMasculino, CategoryC)}
	s := state(EventLivre, 4, ps, nil)

	if _, err := s.Remove("a", "a", now); !errors.Is(err, ErrForbidden) {
		t.Errorf("não organizador: esperava ErrForbidden, veio %v", err)
	}
	if _, err := s.Remove("org", "zz", now); !errors.Is(err, ErrPlayerNotRegistered) {
		t.Errorf("alvo não inscrito: esperava ErrPlayerNotRegistered, veio %v", err)
	}
	// O organizador pode remover mesmo dentro do prazo de 2h.
	s.Event.StartsAt = now.Add(time.Hour)
	m, err := s.Remove("org", "a", now)
	if err != nil || m.Removed == nil || m.Removed.UserID != "a" {
		t.Fatalf("remoção falhou: %+v, %v", m, err)
	}
}

func TestEventState_CancelReason(t *testing.T) {
	s := state(EventLivre, 4, nil, nil)
	reason := "  choveu  "
	if _, err := s.Cancel("org", &reason, now); err != nil {
		t.Fatal(err)
	}
	if s.Event.Status != EventCancelled || s.Event.CancelReason == nil || *s.Event.CancelReason != "choveu" {
		t.Errorf("cancelamento: %+v", s.Event)
	}

	s = state(EventLivre, 4, nil, nil)
	long := fmt.Sprintf("%0201d", 0)
	if _, err := s.Cancel("org", &long, now); err == nil {
		t.Error("motivo com mais de 200 caracteres deveria ser recusado")
	}

	s = state(EventLivre, 4, nil, nil)
	blank := "   "
	_, _ = s.Cancel("org", &blank, now)
	if s.Event.CancelReason != nil {
		t.Error("motivo em branco deveria virar nil")
	}
}

func TestEvent_AcceptsProfileChange(t *testing.T) {
	ev := futureEvent(EventMisto, 4, 2, 1) // 2 homens, 1 mulher
	man := User{Gender: GenderMasculino, Category: CategoryC}
	woman := User{Gender: GenderFeminino, Category: CategoryC}

	if !ev.AcceptsProfileChange(woman, User{Gender: GenderFeminino, Category: CategoryB}) {
		t.Error("C → B em evento C deveria ser aceito")
	}
	if ev.AcceptsProfileChange(woman, User{Gender: GenderFeminino, Category: CategoryA}) {
		t.Error("C → A em evento C deveria ser recusado")
	}
	if ev.AcceptsProfileChange(woman, man) {
		t.Error("virar o 3º homem num misto de 4 deveria ser recusado")
	}
	if !ev.AcceptsProfileChange(man, woman) {
		t.Error("homem → mulher (2ª mulher) deveria ser aceito")
	}
}
