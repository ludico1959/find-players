package http

import (
	"net/http"

	"find-players/internal/ports"
)

type passwordResetHandlers struct {
	resets ports.PasswordResetUseCases
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type resetPasswordRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	NewPassword string `json:"new_password"`
}

// forgot: POST /auth/password/forgot — sempre 204, exista o email ou não.
func (h passwordResetHandlers) forgot(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.resets.RequestPasswordReset(r.Context(), req.Email); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// reset: POST /auth/password/reset — troca a senha e já devolve um token (como o login).
func (h passwordResetHandlers) reset(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := h.resets.ResetPassword(r.Context(), req.Email, req.Code, req.NewPassword)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, authResponse{Token: res.Token, User: toUserResponse(res.User)})
}
