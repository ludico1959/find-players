package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// EventGender define quem pode participar de uma partida.
type EventGender string

const (
	EventMasculino EventGender = "masculino" // só jogadores do gênero masculino
	EventFeminino  EventGender = "feminino"  // só jogadoras do gênero feminino
	EventMisto     EventGender = "misto"     // duplas formadas por 1 homem + 1 mulher
	EventLivre     EventGender = "livre"     // sem restrição
)

var EventGenders = []EventGender{EventMasculino, EventFeminino, EventMisto, EventLivre}

func (g EventGender) Valid() bool {
	switch g {
	case EventMasculino, EventFeminino, EventMisto, EventLivre:
		return true
	}
	return false
}

// Allows informa se um jogador do gênero informado pode participar.
func (g EventGender) Allows(p Gender) bool {
	switch g {
	case EventMasculino:
		return p == GenderMasculino
	case EventFeminino:
		return p == GenderFeminino
	case EventMisto, EventLivre:
		return p.Valid()
	}
	return false
}

type EventStatus string

const (
	EventOpen      EventStatus = "open"
	EventCancelled EventStatus = "cancelled"
)

const (
	MinPlayers           = 2
	MaxPlayers           = 64
	MinPlayersMisto      = 4 // duas duplas
	DescriptionMaxLength = 1000
)

type Event struct {
	ID           string
	CreatorID    string
	CreatorName  string
	StartsAt     time.Time
	Category     Category
	Gender       EventGender
	MaxPlayers   int
	Venue        Venue // local pré-cadastrado (preenchido pelo repositório)
	Description  *string
	Status       EventStatus
	CancelReason *string
	CreatedAt    time.Time
	UpdatedAt    time.Time

	// Preenchidos pelo repositório a partir das inscrições.
	MaleCount             int
	FemaleCount           int
	ParticipantCategories []Category // categorias distintas dos inscritos
	WaitlistCount         int
	ViewerRegistered      bool // o usuário que fez a consulta está inscrito
	ViewerWaitlisted      bool // o usuário que fez a consulta está na lista de espera
}

// Participant é um jogador inscrito em um evento.
type Participant struct {
	UserID       string
	Name         string
	Gender       Gender
	Category     Category
	RegisteredAt time.Time
}

func (e Event) Registered() int { return e.MaleCount + e.FemaleCount }

func (e Event) SpotsLeft() int { return max(0, e.MaxPlayers-e.Registered()) }

func (e Event) countOf(g Gender) int {
	switch g {
	case GenderMasculino:
		return e.MaleCount
	case GenderFeminino:
		return e.FemaleCount
	}
	return 0
}

// SpotsLeftFor retorna quantas vagas ainda existem para um jogador do gênero informado.
// No misto, cada gênero ocupa no máximo metade das vagas.
func (e Event) SpotsLeftFor(g Gender) int {
	if !e.Gender.Allows(g) {
		return 0
	}
	left := e.SpotsLeft()
	if e.Gender == EventMisto {
		left = min(left, e.MaxPlayers/2-e.countOf(g))
	}
	return max(0, left)
}

func (e Event) hasStarted(now time.Time) bool { return !e.StartsAt.After(now) }

// CheckCanJoin aplica as regras de elegibilidade e vagas para um jogador.
// (Inscrição duplicada é verificada em EventState, que conhece a lista de inscritos.)
func (e Event) CheckCanJoin(u User, now time.Time) error {
	switch {
	case e.Status == EventCancelled:
		return ErrEventCancelled
	case e.hasStarted(now):
		return ErrEventStarted
	case !e.Gender.Allows(u.Gender):
		return ErrGenderNotAllowed
	case !u.Category.CanPlayIn(e.Category):
		return ErrCategoryNotAllowed
	case e.SpotsLeft() == 0:
		return ErrEventFull
	case e.SpotsLeftFor(u.Gender) == 0:
		return ErrGenderSpotsFull
	}
	return nil
}

// CheckCanManage garante que só o criador edite ou cancele um evento ainda aberto e futuro.
func (e Event) CheckCanManage(userID string, now time.Time) error {
	switch {
	case e.CreatorID != userID:
		return ErrForbidden
	case e.Status == EventCancelled:
		return ErrEventCancelled
	case e.hasStarted(now):
		return ErrEventStarted
	}
	return nil
}

// EventInput são os campos editáveis de um evento (criação e edição).
type EventInput struct {
	StartsAt    time.Time
	Category    Category
	Gender      EventGender
	MaxPlayers  int
	VenueID     string // um dos locais pré-cadastrados (GET /venues)
	Description *string
}

// Validate normaliza e valida os campos. now é injetado para facilitar os testes.
func (in *EventInput) Validate(now time.Time) error {
	in.VenueID = strings.TrimSpace(in.VenueID)
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if d == "" {
			in.Description = nil
		} else {
			in.Description = &d
		}
	}

	var v validator

	if in.StartsAt.IsZero() {
		v.add("starts_at", "obrigatório")
	} else if !in.StartsAt.After(now) {
		v.add("starts_at", "deve ser no futuro")
	}

	if !in.Category.Valid() {
		v.add("category", "valor inválido")
	}

	if !in.Gender.Valid() {
		v.add("gender", "valor inválido")
	}

	switch {
	case in.MaxPlayers < MinPlayers || in.MaxPlayers > MaxPlayers:
		v.add("max_players", "deve estar entre 2 e 64")
	case in.Gender == EventMisto && (in.MaxPlayers < MinPlayersMisto || in.MaxPlayers%2 != 0):
		v.add("max_players", "no misto deve ser par e no mínimo 4 (duplas de 1 homem + 1 mulher)")
	}

	// O formato é conferido aqui; se o local existe e está ativo, a camada de aplicação confere.
	switch {
	case in.VenueID == "":
		v.add("venue_id", "obrigatório")
	case !ValidVenueID(in.VenueID):
		v.add("venue_id", VenueNotFoundMsg)
	}

	if in.Description != nil {
		switch {
		case utf8.RuneCountInString(*in.Description) > DescriptionMaxLength:
			v.add("description", "deve ter no máximo 1000 caracteres")
		case HasControlChars(*in.Description, true):
			v.add("description", invalidTextMsg)
		}
	}

	return v.err()
}

// Apply aplica uma edição validada, garantindo que os inscritos atuais continuem cabendo no evento.
func (e *Event) Apply(in EventInput) error {
	var v validator

	if in.MaxPlayers < e.Registered() {
		v.add("max_players", "menor que o número de inscritos")
	}
	switch in.Gender {
	case EventMasculino:
		if e.FemaleCount > 0 {
			v.add("gender", "há jogadoras inscritas")
		}
	case EventFeminino:
		if e.MaleCount > 0 {
			v.add("gender", "há jogadores inscritos")
		}
	case EventMisto:
		if e.MaleCount > in.MaxPlayers/2 || e.FemaleCount > in.MaxPlayers/2 {
			v.add("gender", "inscritos de um mesmo gênero excedem metade das vagas")
		}
	}
	for _, pc := range e.ParticipantCategories {
		if !pc.CanPlayIn(in.Category) {
			v.add("category", "há inscritos de categorias incompatíveis (jogador "+string(pc)+")")
			break
		}
	}
	if err := v.err(); err != nil {
		return err
	}

	e.StartsAt = in.StartsAt
	e.Category = in.Category
	e.Gender = in.Gender
	e.MaxPlayers = in.MaxPlayers
	if e.Venue.ID != in.VenueID {
		e.Venue = Venue{ID: in.VenueID} // os demais dados são recarregados do banco
	}
	e.Description = in.Description
	return nil
}

// EventFilter define a busca de eventos (calendário e "meus eventos").
type EventFilter struct {
	From             time.Time
	To               time.Time
	Category         Category    // opcional
	Gender           EventGender // opcional
	CreatorID        string      // opcional: eventos criados por este usuário
	ParticipantID    string      // opcional: eventos em que este usuário está inscrito
	WaitlistUserID   string      // opcional: eventos em que este usuário está na lista de espera
	VenueID          string      // opcional: eventos neste local
	IncludeCancelled bool
	ViewerID         string // preenche Event.ViewerRegistered

	// Query: texto buscado no nome, bairro e cidade do local e na descrição (sem diferenciar maiúsculas e acentos).
	Query string
	// OnlyEligible: só eventos cujo gênero e categoria aceitam o ViewerID. A camada de
	// aplicação traduz isso em Genders/Categories com RestrictTo.
	OnlyEligible bool
	Genders      []EventGender // opcional: o evento deve ter um destes gêneros
	Categories   []Category    // opcional: o evento deve ter uma destas categorias
	// Limit: máximo de eventos retornados (0 = sem limite).
	Limit int
}

const (
	DefaultListRange = 31 * 24 * time.Hour
	MaxListRange     = 93 * 24 * time.Hour
	// MaxListResults: o calendário devolve no máximo esta quantidade; acima disso a
	// resposta indica "truncated" e o app deve pedir um intervalo menor ou filtrar.
	MaxListResults = 500
	QueryMaxLength = 100
)

// RestrictTo limita a busca aos eventos em que u pode jogar (gênero e categoria).
// Eventos lotados continuam na lista: dá para entrar na lista de espera.
func (f *EventFilter) RestrictTo(u User) {
	f.Genders = nil
	for _, g := range EventGenders {
		if g.Allows(u.Gender) {
			f.Genders = append(f.Genders, g)
		}
	}
	f.Categories = u.Category.PlayableEvents()
}

// Normalize aplica valores padrão e valida o filtro.
func (f *EventFilter) Normalize(now time.Time) error {
	if f.From.IsZero() {
		f.From = now
	}
	if f.To.IsZero() {
		f.To = f.From.Add(DefaultListRange)
	}

	var v validator
	if !f.To.After(f.From) {
		v.add("to", "deve ser depois de from")
	} else if f.To.Sub(f.From) > MaxListRange {
		v.add("to", "intervalo máximo de 93 dias")
	}
	if f.Category != "" && !f.Category.Valid() {
		v.add("category", "valor inválido")
	}
	if f.Gender != "" && !f.Gender.Valid() {
		v.add("gender", "valor inválido")
	}
	if f.VenueID != "" && !ValidVenueID(f.VenueID) {
		v.add("venue_id", "valor inválido")
	}
	f.Query = strings.TrimSpace(f.Query)
	switch {
	case utf8.RuneCountInString(f.Query) > QueryMaxLength:
		v.add("q", "deve ter no máximo 100 caracteres")
	case HasControlChars(f.Query, false):
		v.add("q", invalidTextMsg)
	}
	return v.err()
}

// AcceptsProfileChange informa se um inscrito continuaria compatível com o evento
// após mudar de gênero/categoria de "before" para "after".
func (e Event) AcceptsProfileChange(before, after User) bool {
	if !e.Gender.Allows(after.Gender) || !after.Category.CanPlayIn(e.Category) {
		return false
	}
	if e.Gender == EventMisto && before.Gender != after.Gender {
		return e.countOf(after.Gender)+1 <= e.MaxPlayers/2
	}
	return true
}
