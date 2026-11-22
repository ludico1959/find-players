// Package domain contém as entidades e regras de negócio, sem dependências de infraestrutura.
package domain

import (
	"errors"
	"sort"
	"strings"
)

var (
	ErrNotFound           = errors.New("não encontrado")
	ErrEmailTaken         = errors.New("email já cadastrado")
	ErrInvalidCredentials = errors.New("email ou senha inválidos")
	ErrUnauthorized       = errors.New("não autenticado")
	ErrForbidden          = errors.New("sem permissão")
	ErrInvalidResetCode   = errors.New("código inválido ou expirado; peça um novo")

	ErrEventCancelled      = errors.New("evento cancelado")
	ErrEventStarted        = errors.New("evento já começou")
	ErrEventFull           = errors.New("evento lotado")
	ErrGenderNotAllowed    = errors.New("gênero não permitido neste evento")
	ErrGenderSpotsFull     = errors.New("não há mais vagas para o seu gênero neste evento misto")
	ErrCategoryNotAllowed  = errors.New("sua categoria não pode jogar neste evento (permitido: mesma categoria, uma acima ou uma abaixo)")
	ErrAlreadyRegistered   = errors.New("você já está inscrito neste evento")
	ErrNotRegistered       = errors.New("você não está inscrito neste evento")
	ErrPlayerNotRegistered = errors.New("jogador não está inscrito neste evento")
	ErrLeaveDeadline       = errors.New("prazo para desistir encerrado (até 2 horas antes do jogo)")

	ErrAlreadyWaitlisted = errors.New("você já está na lista de espera deste evento")
	ErrNotWaitlisted     = errors.New("você não está na lista de espera deste evento")
	ErrEventHasSpots     = errors.New("o evento tem vagas para você: inscreva-se diretamente")
)

// ValidationError agrupa erros de validação por campo, para o frontend exibir em formulários.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e.Fields[k])
	}
	return "dados inválidos: " + strings.Join(parts, "; ")
}

// validator acumula erros de campo; err() retorna nil se não houver nenhum.
type validator struct {
	fields map[string]string
}

func (v *validator) add(field, msg string) {
	if v.fields == nil {
		v.fields = map[string]string{}
	}
	if _, exists := v.fields[field]; !exists {
		v.fields[field] = msg
	}
}

func (v *validator) err() error {
	if len(v.fields) == 0 {
		return nil
	}
	return &ValidationError{Fields: v.fields}
}
