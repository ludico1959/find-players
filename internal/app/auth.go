// Package app contém os casos de uso, orquestrando domínio e portas.
package app

import (
	"context"
	"errors"
	"fmt"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

type AuthService struct {
	users  ports.UserRepository
	hasher ports.PasswordHasher
	tokens ports.TokenIssuer

	// dummyHash é usado quando o email não existe, para que o tempo de resposta do login
	// seja parecido nos dois casos e não revele quais emails estão cadastrados.
	dummyHash string
}

func NewAuthService(users ports.UserRepository, hasher ports.PasswordHasher, tokens ports.TokenIssuer) (*AuthService, error) {
	dummy, err := hasher.Hash("dummy-password-for-timing")
	if err != nil {
		return nil, fmt.Errorf("gerar hash fictício: %w", err)
	}
	return &AuthService{users: users, hasher: hasher, tokens: tokens, dummyHash: dummy}, nil
}

func (s *AuthService) Register(ctx context.Context, in domain.NewUserInput) (ports.AuthResult, error) {
	if err := in.Validate(); err != nil {
		return ports.AuthResult{}, err
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return ports.AuthResult{}, fmt.Errorf("gerar hash da senha: %w", err)
	}

	u := domain.User{
		Name:         in.Name,
		Email:        in.Email,
		PasswordHash: hash,
		Gender:       in.Gender,
		Category:     in.Category,
	}
	if err := s.users.Create(ctx, &u); err != nil {
		return ports.AuthResult{}, err
	}

	token, err := s.tokens.Issue(u.ID)
	if err != nil {
		return ports.AuthResult{}, fmt.Errorf("emitir token: %w", err)
	}
	return ports.AuthResult{User: u, Token: token}, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (ports.AuthResult, error) {
	email = domain.NormalizeEmail(email)
	var u domain.User
	var err error
	if domain.HasControlChars(email, false) {
		err = domain.ErrNotFound // nenhum email cadastrado tem esses caracteres
	} else {
		u, err = s.users.FindByEmail(ctx, email)
	}
	if errors.Is(err, domain.ErrNotFound) {
		_ = s.hasher.Compare(s.dummyHash, password)
		return ports.AuthResult{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return ports.AuthResult{}, err
	}

	if err := s.hasher.Compare(u.PasswordHash, password); err != nil {
		return ports.AuthResult{}, domain.ErrInvalidCredentials
	}

	token, err := s.tokens.Issue(u.ID)
	if err != nil {
		return ports.AuthResult{}, fmt.Errorf("emitir token: %w", err)
	}
	return ports.AuthResult{User: u, Token: token}, nil
}

// Authenticate valida o token e confirma que a conta ainda existe (não foi excluída) e
// que a senha não foi trocada depois que o token foi emitido.
func (s *AuthService) Authenticate(ctx context.Context, token string) (string, error) {
	id, issuedAt, err := s.tokens.Parse(token)
	if err != nil {
		return "", err
	}
	u, err := s.users.FindByID(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return "", domain.ErrUnauthorized
	} else if err != nil {
		return "", err
	}
	if u.TokenRevoked(issuedAt) {
		return "", domain.ErrUnauthorized
	}
	return id, nil
}

func (s *AuthService) GetUser(ctx context.Context, id string) (domain.User, error) {
	return s.users.FindByID(ctx, id)
}
