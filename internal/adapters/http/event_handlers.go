package http

import (
	"net/http"
	"time"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

type eventRequest struct {
	StartsAt    time.Time `json:"starts_at"`
	Category    string    `json:"category"`
	Gender      string    `json:"gender"`
	MaxPlayers  int       `json:"max_players"`
	VenueID     string    `json:"venue_id"`
	Description *string   `json:"description"`
}

type createEventRequest struct {
	eventRequest
	// Join inscreve o criador como jogador do evento.
	Join bool `json:"join"`
}

func (r eventRequest) toInput() domain.EventInput {
	return domain.EventInput{
		StartsAt:    r.StartsAt,
		Category:    domain.Category(r.Category),
		Gender:      domain.EventGender(r.Gender),
		MaxPlayers:  r.MaxPlayers,
		VenueID:     r.VenueID,
		Description: r.Description,
	}
}

type venueResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Address      string `json:"address"`
	Neighborhood string `json:"neighborhood"`
	City         string `json:"city"`
}

func toVenueResponse(v domain.Venue) venueResponse {
	return venueResponse{ID: v.ID, Name: v.Name, Address: v.Address, Neighborhood: v.Neighborhood, City: v.City}
}

type creatorResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type eventResponse struct {
	ID       string          `json:"id"`
	Creator  creatorResponse `json:"creator"`
	StartsAt time.Time       `json:"starts_at"`
	Category string          `json:"category"`
	// Categorias de jogador que podem se inscrever (a do evento, uma acima e uma abaixo).
	AllowedCategories []string `json:"allowed_categories"`
	Gender            string   `json:"gender"`
	MaxPlayers        int      `json:"max_players"`
	RegisteredCount   int      `json:"registered_count"`
	SpotsLeft         int      `json:"spots_left"`
	// Só no misto: vagas restantes por gênero.
	SpotsLeftByGender map[string]int `json:"spots_left_by_gender,omitempty"`
	Venue             venueResponse  `json:"venue"`
	Description       *string        `json:"description"`
	Status            string         `json:"status"`
	CancelReason      *string        `json:"cancel_reason"`
	WaitlistCount     int            `json:"waitlist_count"`
	// Dependem de quem consulta: sempre presentes na API REST, omitidos no WebSocket.
	IsRegistered *bool     `json:"is_registered,omitempty"`
	IsWaitlisted *bool     `json:"is_waitlisted,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func toEventResponse(e domain.Event) eventResponse {
	res := eventResponse{
		ID:              e.ID,
		Creator:         creatorResponse{ID: e.CreatorID, Name: e.CreatorName},
		StartsAt:        e.StartsAt,
		Category:        string(e.Category),
		Gender:          string(e.Gender),
		MaxPlayers:      e.MaxPlayers,
		RegisteredCount: e.Registered(),
		SpotsLeft:       e.SpotsLeft(),
		Venue:           toVenueResponse(e.Venue),
		Description:     e.Description,
		Status:          string(e.Status),
		CancelReason:    e.CancelReason,
		WaitlistCount:   e.WaitlistCount,
		IsRegistered:    &e.ViewerRegistered,
		IsWaitlisted:    &e.ViewerWaitlisted,
		CreatedAt:       e.CreatedAt,
		UpdatedAt:       e.UpdatedAt,
	}
	for _, c := range e.Category.AllowedPlayers() {
		res.AllowedCategories = append(res.AllowedCategories, string(c))
	}
	if e.Gender == domain.EventMisto {
		res.SpotsLeftByGender = map[string]int{
			string(domain.GenderMasculino): e.SpotsLeftFor(domain.GenderMasculino),
			string(domain.GenderFeminino):  e.SpotsLeftFor(domain.GenderFeminino),
		}
	}
	return res
}

func toEventResponses(events []domain.Event) []eventResponse {
	out := make([]eventResponse, len(events))
	for i, e := range events {
		out[i] = toEventResponse(e)
	}
	return out
}

type participantResponse struct {
	UserID       string    `json:"user_id"`
	Name         string    `json:"name"`
	Gender       string    `json:"gender"`
	Category     string    `json:"category"`
	RegisteredAt time.Time `json:"registered_at"`
}

type waitlistEntryResponse struct {
	Position int       `json:"position"`
	UserID   string    `json:"user_id"`
	Name     string    `json:"name"`
	Gender   string    `json:"gender"`
	Category string    `json:"category"`
	JoinedAt time.Time `json:"joined_at"`
}

type eventDetailsResponse struct {
	eventResponse
	Participants []participantResponse   `json:"participants"`
	Waitlist     []waitlistEntryResponse `json:"waitlist"`
}

type cancelEventRequest struct {
	Reason *string `json:"reason"`
}

type eventHandlers struct {
	events ports.EventUseCases
}

func (h eventHandlers) list(w http.ResponseWriter, r *http.Request) {
	f, ok := parseEventFilter(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	switch q.Get("eligible") {
	case "", "false":
	case "true":
		f.OnlyEligible = true
	default:
		writeErrorBody(w, http.StatusBadRequest, "invalid_query", "parâmetros inválidos",
			map[string]string{"eligible": "use true ou false"})
		return
	}
	f.Query = q.Get("q")
	f.VenueID = q.Get("venue_id")
	f.ViewerID = userIDFrom(r.Context())
	page, err := h.events.List(r.Context(), f)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": toEventResponses(page.Events), "truncated": page.Truncated})
}

func (h eventHandlers) myEvents(w http.ResponseWriter, r *http.Request) {
	f, ok := parseEventFilter(w, r)
	if !ok {
		return
	}
	my, err := h.events.MyEvents(r.Context(), userIDFrom(r.Context()), f)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created":    toEventResponses(my.Created),
		"joined":     toEventResponses(my.Joined),
		"waitlisted": toEventResponses(my.Waitlisted),
	})
}

func (h eventHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req createEventRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ev, err := h.events.Create(r.Context(), userIDFrom(r.Context()), req.toInput(), req.Join)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toEventResponse(ev))
}

func (h eventHandlers) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	d, err := h.events.Get(r.Context(), id, userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	ps := make([]participantResponse, len(d.Participants))
	for i, p := range d.Participants {
		ps[i] = participantResponse{
			UserID: p.UserID, Name: p.Name, Gender: string(p.Gender),
			Category: string(p.Category), RegisteredAt: p.RegisteredAt,
		}
	}
	wl := make([]waitlistEntryResponse, len(d.Waitlist))
	for i, e := range d.Waitlist {
		wl[i] = waitlistEntryResponse{
			Position: i + 1, UserID: e.UserID, Name: e.Name, Gender: string(e.Gender),
			Category: string(e.Category), JoinedAt: e.JoinedAt,
		}
	}
	writeJSON(w, http.StatusOK, eventDetailsResponse{eventResponse: toEventResponse(d.Event), Participants: ps, Waitlist: wl})
}

func (h eventHandlers) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req eventRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ev, err := h.events.Update(r.Context(), id, userIDFrom(r.Context()), req.toInput())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toEventResponse(ev))
}

func (h eventHandlers) cancel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req cancelEventRequest // corpo opcional: {"reason": "choveu"}
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	if err := h.events.Cancel(r.Context(), id, userIDFrom(r.Context()), req.Reason); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h eventHandlers) join(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	ev, err := h.events.Join(r.Context(), id, userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toEventResponse(ev))
}

func (h eventHandlers) leave(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.events.Leave(r.Context(), id, userIDFrom(r.Context())); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// removePlayer: DELETE /events/{id}/registrations/{userId} — só o organizador.
func (h eventHandlers) removePlayer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	target, ok := pathUUID(w, r, "userId")
	if !ok {
		return
	}
	ev, err := h.events.RemovePlayer(r.Context(), id, userIDFrom(r.Context()), target)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toEventResponse(ev))
}

func (h eventHandlers) joinWaitlist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	ev, err := h.events.JoinWaitlist(r.Context(), id, userIDFrom(r.Context()))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toEventResponse(ev))
}

func (h eventHandlers) leaveWaitlist(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.events.LeaveWaitlist(r.Context(), id, userIDFrom(r.Context())); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// parseEventFilter lê ?from=&to= (RFC 3339, ex.: 2026-11-01T00:00:00-03:00), ?category= e ?gender=.
func parseEventFilter(w http.ResponseWriter, r *http.Request) (domain.EventFilter, bool) {
	q := r.URL.Query()
	var f domain.EventFilter
	fields := map[string]string{}

	for name, dst := range map[string]*time.Time{"from": &f.From, "to": &f.To} {
		if v := q.Get(name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				fields[name] = "use o formato RFC 3339, ex.: 2026-11-01T00:00:00-03:00"
				continue
			}
			*dst = t
		}
	}
	if len(fields) > 0 {
		writeErrorBody(w, http.StatusBadRequest, "invalid_query", "parâmetros inválidos", fields)
		return f, false
	}

	f.Category = domain.Category(q.Get("category"))
	f.Gender = domain.EventGender(q.Get("gender"))
	return f, true
}

// pathUUID lê um UUID do caminho; IDs malformados respondem 404, como um ID inexistente.
func pathUUID(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	id := r.PathValue(name)
	if !isUUID(id) {
		writeError(w, r, domain.ErrNotFound)
		return "", false
	}
	return id, true
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
				return false
			}
		}
	}
	return true
}
