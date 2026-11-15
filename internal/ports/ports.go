// Package ports define as interfaces (portas) entre a aplicação e o mundo externo.
// Os adapters implementam essas interfaces; a camada app depende apenas delas.
package ports

import (
	"context"

	"find-players/internal/domain"
)

// UserRepository persiste usuários.
type UserRepository interface {
	// Create insere o usuário e preenche ID e CreatedAt. Retorna domain.ErrEmailTaken se o email já existir.
	Create(ctx context.Context, u *domain.User) error
	// FindByEmail retorna domain.ErrNotFound se não existir. O email já chega normalizado.
	FindByEmail(ctx context.Context, email string) (domain.User, error)
	// FindByID retorna domain.ErrNotFound se não existir.
	FindByID(ctx context.Context, id string) (domain.User, error)
}

// PasswordHasher gera e verifica hashes de senha.
type PasswordHasher interface {
	Hash(password string) (string, error)
	// Compare retorna erro se a senha não corresponder ao hash.
	Compare(hash, password string) error
}

// TokenIssuer emite e valida tokens de acesso.
type TokenIssuer interface {
	Issue(userID string) (string, error)
	// Parse valida o token e retorna o ID do usuário. Retorna domain.ErrUnauthorized se inválido.
	Parse(token string) (string, error)
}
