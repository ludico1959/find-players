package http

import (
	"net/http"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

type accountHandlers struct {
	accounts ports.AccountUseCases
}

// updateProfileRequest: campos ausentes não são alterados.
type updateProfileRequest struct {
	Name     *string `json:"name"`
	Gender   *string `json:"gender"`
	Category *string `json:"category"`
}

func (h accountHandlers) updateProfile(w http.ResponseWriter, r *http.Request) {
	var req updateProfileRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	upd := domain.UserUpdate{Name: req.Name}
	if req.Gender != nil {
		g := domain.Gender(*req.Gender)
		upd.Gender = &g
	}
	if req.Category != nil {
		c := domain.Category(*req.Category)
		upd.Category = &c
	}
	u, err := h.accounts.UpdateProfile(r.Context(), userIDFrom(r.Context()), upd)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserResponse(u))
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h accountHandlers) changePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	token, err := h.accounts.ChangePassword(r.Context(), userIDFrom(r.Context()), req.CurrentPassword, req.NewPassword)
	if err != nil {
		writeError(w, r, err)
		return
	}
	// Os outros aparelhos são desconectados; este recebe um token novo.
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

type deleteAccountRequest struct {
	Password string `json:"password"`
}

// deleteAccount: DELETE /me {"password": "..."} — confirma a senha antes de excluir.
func (h accountHandlers) deleteAccount(w http.ResponseWriter, r *http.Request) {
	var req deleteAccountRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.accounts.DeleteAccount(r.Context(), userIDFrom(r.Context()), req.Password); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
