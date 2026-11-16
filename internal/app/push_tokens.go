package app

import (
	"context"
	"strings"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

type PushTokenService struct {
	tokens ports.PushTokenRepository
	sender ports.PushSender // conhece o formato do token do serviço de push em uso
}

func NewPushTokenService(tokens ports.PushTokenRepository, sender ports.PushSender) *PushTokenService {
	return &PushTokenService{tokens: tokens, sender: sender}
}

func (s *PushTokenService) validateToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if !s.sender.ValidToken(token) {
		return "", &domain.ValidationError{Fields: map[string]string{"token": "token de push inválido"}}
	}
	return token, nil
}

// Register associa o token do aparelho ao usuário (chamar após o login e quando o token mudar).
func (s *PushTokenService) Register(ctx context.Context, userID, token string) error {
	token, err := s.validateToken(token)
	if err != nil {
		return err
	}
	return s.tokens.Save(ctx, userID, token)
}

// Unregister remove o token (chamar no logout).
func (s *PushTokenService) Unregister(ctx context.Context, userID, token string) error {
	token, err := s.validateToken(token)
	if err != nil {
		return err
	}
	return s.tokens.Delete(ctx, userID, token)
}
