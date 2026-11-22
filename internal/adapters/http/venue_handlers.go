package http

import (
	"net/http"

	"find-players/internal/ports"
)

type venueHandlers struct {
	venues ports.VenueUseCases
}

// list: GET /venues — os locais onde é possível marcar jogos (o app mostra como lista de escolha).
func (h venueHandlers) list(w http.ResponseWriter, r *http.Request) {
	venues, err := h.venues.ListVenues(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]venueResponse, len(venues))
	for i, v := range venues {
		out[i] = toVenueResponse(v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"venues": out})
}
