// Package ports define as interfaces (portas) entre a aplicação e o mundo externo.
//
//   - Portas de saída (este arquivo): o que a aplicação precisa do mundo externo
//     (banco, push, senhas, tokens). Implementadas pelos adaptadores de saída.
//   - Portas de entrada (usecases.go): o que a aplicação oferece. Implementadas
//     por internal/app e usadas pelos adaptadores de entrada (HTTP, WebSocket).
package ports

import (
	"context"
	"time"

	"find-players/internal/domain"
)

// UserRepository persiste usuários.
type UserRepository interface {
	// Create insere o usuário e preenche ID e CreatedAt. Retorna domain.ErrEmailTaken se o email já existir.
	Create(ctx context.Context, u *domain.User) error
	// FindByEmail retorna domain.ErrNotFound se não existir. O email já chega normalizado.
	FindByEmail(ctx context.Context, email string) (domain.User, error)
	// FindByID retorna domain.ErrNotFound se não existir (ou se a conta foi excluída).
	FindByID(ctx context.Context, id string) (domain.User, error)
	// Update persiste nome, gênero e categoria.
	Update(ctx context.Context, u domain.User) error
	// UpdatePassword grava o novo hash e a data da troca (User.PasswordChangedAt).
	// changedAt vem do relógio da aplicação, o mesmo usado para emitir tokens.
	UpdatePassword(ctx context.Context, id, passwordHash string, changedAt time.Time) error
	// Anonymize remove os dados pessoais da conta (exclusão, LGPD), seus tokens de push
	// e suas entradas em listas de espera. O registro é mantido para o histórico de jogos.
	Anonymize(ctx context.Context, id string) error
}

// VenueRepository lê os locais pré-cadastrados (a lista é mantida por migrações).
type VenueRepository interface {
	// List retorna os locais ativos, em ordem alfabética.
	List(ctx context.Context) ([]domain.Venue, error)
	// FindByID retorna o local (ativo ou não) ou domain.ErrNotFound.
	FindByID(ctx context.Context, id string) (domain.Venue, error)
}

// PasswordResetRepository guarda os pedidos de recuperação de senha (um ativo por usuário).
type PasswordResetRepository interface {
	// Find retorna o pedido do usuário ou domain.ErrNotFound.
	Find(ctx context.Context, userID string) (domain.PasswordReset, error)
	// Save cria o pedido ou substitui o anterior (zerando as tentativas).
	Save(ctx context.Context, p domain.PasswordReset) error
	// UseAttempt conta uma tentativa de forma atômica e retorna o pedido. Retorna
	// domain.ErrNotFound se não houver pedido ou se as maxAttempts já foram usadas.
	UseAttempt(ctx context.Context, userID string, maxAttempts int) (domain.PasswordReset, error)
	Delete(ctx context.Context, userID string) error
}

// Mailer envia emails (ex.: código de recuperação de senha).
type Mailer interface {
	Send(ctx context.Context, msg domain.Email) error
}

// EventRepository persiste eventos, inscrições e listas de espera.
//
// Alterações em um evento existente passam por Mutate: o repositório TRAVA o evento
// (SELECT ... FOR UPDATE), carrega o estado completo e chama fn, que aplica as regras
// de negócio do domínio e devolve uma domain.Mutation. O repositório persiste a Mutation
// na mesma transação. Assim, inscrições simultâneas são serializadas e a promoção da
// lista de espera é atômica com a saída que liberou a vaga.
type EventRepository interface {
	// Create insere o evento e preenche ID/CreatedAt/UpdatedAt.
	// Se creatorJoins, inscreve o criador na mesma transação.
	Create(ctx context.Context, e *domain.Event, creatorJoins bool) error
	// FindByID retorna o evento com contagens. viewerID (pode ser vazio) preenche ViewerRegistered/ViewerWaitlisted.
	FindByID(ctx context.Context, id, viewerID string) (domain.Event, error)
	List(ctx context.Context, f domain.EventFilter) ([]domain.Event, error)
	ListParticipants(ctx context.Context, eventID string) ([]domain.Participant, error)
	ListWaitlist(ctx context.Context, eventID string) ([]domain.WaitlistEntry, error)

	Mutate(ctx context.Context, eventID string, fn func(*domain.EventState) (domain.Mutation, error)) error
}

// ChangePublisher recebe as mudanças de eventos já confirmadas no banco.
// A implementação deve ser rápida e não bloquear a requisição (ex.: fila assíncrona).
type ChangePublisher interface {
	Publish(ctx context.Context, c domain.EventChange)
}

// ChangeHandler processa uma mudança (ex.: enviar push, avisar clientes WebSocket).
type ChangeHandler interface {
	Handle(ctx context.Context, c domain.EventChange) error
}

// PushTokenRepository guarda os tokens de push dos aparelhos de cada usuário.
type PushTokenRepository interface {
	// Save associa o token ao usuário (se o token já existia em outra conta, passa para esta).
	Save(ctx context.Context, userID, token string) error
	Delete(ctx context.Context, userID, token string) error
	// DeleteTokens remove tokens inválidos, independentemente do usuário.
	DeleteTokens(ctx context.Context, tokens []string) error
	TokensForUsers(ctx context.Context, userIDs []string) ([]string, error)
	TokensForAudience(ctx context.Context, a domain.Audience) ([]string, error)
}

// PushSender envia notificações push. Retorna os tokens que não são mais válidos.
type PushSender interface {
	Send(ctx context.Context, msgs []domain.PushMessage) (invalidTokens []string, err error)
	// ValidToken diz se o token do aparelho tem o formato aceito pelo serviço de push.
	ValidToken(token string) bool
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
	// Parse valida o token e retorna o ID do usuário e a data de emissão.
	// Retorna domain.ErrUnauthorized se inválido.
	Parse(token string) (userID string, issuedAt time.Time, err error)
}
