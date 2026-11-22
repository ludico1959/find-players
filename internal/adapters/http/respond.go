package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"find-players/internal/domain"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// errorResponse é o formato padrão de erro da API:
// {"error": {"code": "validation_error", "message": "...", "fields": {"email": "..."}}}
type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeErrorBody(w http.ResponseWriter, status int, code, msg string, fields map[string]string) {
	writeJSON(w, status, errorResponse{Error: errorBody{Code: code, Message: msg, Fields: fields}})
}

// domainErrors mapeia erros de domínio para status HTTP e um código estável que o app pode tratar.
var domainErrors = []struct {
	err    error
	status int
	code   string
}{
	{domain.ErrEmailTaken, http.StatusConflict, "email_taken"},
	{domain.ErrInvalidCredentials, http.StatusUnauthorized, "invalid_credentials"},
	{domain.ErrUnauthorized, http.StatusUnauthorized, "unauthorized"},
	{domain.ErrForbidden, http.StatusForbidden, "forbidden"},
	{domain.ErrInvalidResetCode, http.StatusBadRequest, "invalid_reset_code"},
	{domain.ErrNotFound, http.StatusNotFound, "not_found"},
	{domain.ErrEventCancelled, http.StatusConflict, "event_cancelled"},
	{domain.ErrEventStarted, http.StatusConflict, "event_started"},
	{domain.ErrEventFull, http.StatusConflict, "event_full"},
	{domain.ErrGenderNotAllowed, http.StatusConflict, "gender_not_allowed"},
	{domain.ErrGenderSpotsFull, http.StatusConflict, "gender_spots_full"},
	{domain.ErrCategoryNotAllowed, http.StatusConflict, "category_not_allowed"},
	{domain.ErrAlreadyRegistered, http.StatusConflict, "already_registered"},
	{domain.ErrNotRegistered, http.StatusConflict, "not_registered"},
	{domain.ErrPlayerNotRegistered, http.StatusNotFound, "player_not_registered"},
	{domain.ErrLeaveDeadline, http.StatusConflict, "leave_deadline_passed"},
	{domain.ErrAlreadyWaitlisted, http.StatusConflict, "already_waitlisted"},
	{domain.ErrNotWaitlisted, http.StatusConflict, "not_waitlisted"},
	{domain.ErrEventHasSpots, http.StatusConflict, "event_has_spots"},
}

// writeError traduz erros de domínio em respostas HTTP. Erros desconhecidos viram 500 e são logados.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var verr *domain.ValidationError
	if errors.As(err, &verr) {
		writeErrorBody(w, http.StatusUnprocessableEntity, "validation_error", "dados inválidos", verr.Fields)
		return
	}
	for _, de := range domainErrors {
		if errors.Is(err, de.err) {
			var fields map[string]string
			if de.err == domain.ErrEmailTaken {
				fields = map[string]string{"email": "já cadastrado"}
			}
			writeErrorBody(w, de.status, de.code, de.err.Error(), fields)
			return
		}
	}
	slog.ErrorContext(r.Context(), "internal error", "error", err, "path", r.URL.Path)
	writeErrorBody(w, http.StatusInternalServerError, "internal_error", "erro interno", nil)
}

// decodeOptionalJSON é como decodeJSON, mas aceita corpo vazio (dst fica com valores zero).
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeErrorBody(w, http.StatusBadRequest, "invalid_json", "corpo da requisição inválido", nil)
		return false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return decodeJSON(w, r, dst)
}

// decodeJSON lê o corpo como JSON estrito. Em caso de erro já escreve a resposta e retorna false.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeErrorBody(w, http.StatusBadRequest, "invalid_json", "corpo da requisição inválido: "+err.Error(), nil)
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeErrorBody(w, http.StatusBadRequest, "invalid_json", "corpo deve conter um único objeto JSON", nil)
		return false
	}
	return true
}
