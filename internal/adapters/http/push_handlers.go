package http

import (
	"net/http"

	"find-players/internal/ports"
)

type pushTokenRequest struct {
	Token string `json:"token"`
}

type pushHandlers struct {
	tokens ports.PushTokenUseCases
}

// register: PUT /me/push-tokens {"token": "ExponentPushToken[...]"} — idempotente.
func (h pushHandlers) register(w http.ResponseWriter, r *http.Request) {
	var req pushTokenRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.tokens.Register(r.Context(), userIDFrom(r.Context()), req.Token); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unregister: DELETE /me/push-tokens {"token": "..."} — chamar no logout.
func (h pushHandlers) unregister(w http.ResponseWriter, r *http.Request) {
	var req pushTokenRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.tokens.Unregister(r.Context(), userIDFrom(r.Context()), req.Token); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
