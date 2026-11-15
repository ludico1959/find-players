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

// EventRepository persiste eventos e inscrições.
//
// As operações que alteram um evento existente recebem uma função de verificação (check/mutate)
// que é executada com o evento TRAVADO na transação. Assim as regras de negócio ficam no
// domínio, mas são avaliadas sobre um estado consistente — dois usuários não conseguem
// ocupar a última vaga ao mesmo tempo.
type EventRepository interface {
	// Create insere o evento e preenche ID/CreatedAt/UpdatedAt.
	// Se creatorJoins, inscreve o criador na mesma transação.
	Create(ctx context.Context, e *domain.Event, creatorJoins bool) error
	// FindByID retorna o evento com contagens de inscritos. viewerID pode ser vazio.
	FindByID(ctx context.Context, id, viewerID string) (domain.Event, error)
	List(ctx context.Context, f domain.EventFilter) ([]domain.Event, error)
	ListParticipants(ctx context.Context, eventID string) ([]domain.Participant, error)

	// Update trava o evento, chama mutate e persiste o resultado se mutate não retornar erro.
	Update(ctx context.Context, id, viewerID string, mutate func(*domain.Event) error) error
	// Register trava o evento, chama check (com ViewerRegistered preenchido para userID) e inscreve.
	Register(ctx context.Context, eventID, userID string, check func(domain.Event) error) error
	// Unregister trava o evento, chama check e remove a inscrição.
	Unregister(ctx context.Context, eventID, userID string, check func(domain.Event) error) error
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
