package ports

// Portas de entrada (driving ports): os casos de uso que a aplicação oferece.
// Os adaptadores de entrada (HTTP, WebSocket) dependem destas interfaces, nunca das
// implementações em internal/app. Assim podem ser testados com dublês e a aplicação
// pode ganhar outros adaptadores de entrada (ex.: CLI, gRPC) sem mudanças.

import (
	"context"

	"find-players/internal/domain"
)

// AuthResult é o resultado de cadastro e login.
type AuthResult struct {
	Token string
	User  domain.User
}

// EventDetails é o evento com inscritos e lista de espera.
type EventDetails struct {
	Event        domain.Event
	Participants []domain.Participant
	Waitlist     []domain.WaitlistEntry
}

// EventPage é o resultado do calendário. Truncated indica que havia mais eventos do que
// domain.MaxListResults: o app deve pedir um intervalo menor ou usar filtros.
type EventPage struct {
	Events    []domain.Event
	Truncated bool
}

// MyEvents agrupa os eventos de um usuário.
type MyEvents struct {
	Created    []domain.Event
	Joined     []domain.Event
	Waitlisted []domain.Event
}

// Authenticator valida um token de acesso e retorna o ID do usuário.
// Retorna domain.ErrUnauthorized se o token for inválido ou a conta não existir mais.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (string, error)
}

// AuthUseCases: cadastro, login e identificação do usuário.
type AuthUseCases interface {
	Authenticator
	Register(ctx context.Context, in domain.NewUserInput) (AuthResult, error)
	Login(ctx context.Context, email, password string) (AuthResult, error)
	GetUser(ctx context.Context, id string) (domain.User, error)
}

// PasswordResetUseCases: recuperação de senha para quem não consegue entrar.
type PasswordResetUseCases interface {
	// RequestPasswordReset envia um código de recuperação para o email, se ele estiver
	// cadastrado. Não informa se o email existe.
	RequestPasswordReset(ctx context.Context, email string) error
	// ResetPassword troca a senha usando o código recebido, encerra as outras sessões e
	// já autentica o usuário. Código errado, vencido ou esgotado: domain.ErrInvalidResetCode.
	ResetPassword(ctx context.Context, email, code, newPassword string) (AuthResult, error)
}

// AccountUseCases: gestão da própria conta.
type AccountUseCases interface {
	UpdateProfile(ctx context.Context, userID string, upd domain.UserUpdate) (domain.User, error)
	// ChangePassword troca a senha, encerra as outras sessões e retorna um token novo
	// para o aparelho atual.
	ChangePassword(ctx context.Context, userID, current, next string) (token string, err error)
	// DeleteAccount cancela os eventos futuros do usuário, retira-o dos jogos e anonimiza os dados.
	DeleteAccount(ctx context.Context, userID, password string) error
}

// EventUseCases: eventos, inscrições e lista de espera.
type EventUseCases interface {
	Create(ctx context.Context, creatorID string, in domain.EventInput, join bool) (domain.Event, error)
	Get(ctx context.Context, id, viewerID string) (EventDetails, error)
	List(ctx context.Context, f domain.EventFilter) (EventPage, error)
	MyEvents(ctx context.Context, userID string, f domain.EventFilter) (MyEvents, error)
	Update(ctx context.Context, id, userID string, in domain.EventInput) (domain.Event, error)
	Cancel(ctx context.Context, id, userID string, reason *string) error

	Join(ctx context.Context, eventID, userID string) (domain.Event, error)
	Leave(ctx context.Context, eventID, userID string) error
	RemovePlayer(ctx context.Context, eventID, actorID, targetID string) (domain.Event, error)

	JoinWaitlist(ctx context.Context, eventID, userID string) (domain.Event, error)
	LeaveWaitlist(ctx context.Context, eventID, userID string) error
}

// VenueUseCases: a lista de locais onde é possível marcar jogos.
type VenueUseCases interface {
	ListVenues(ctx context.Context) ([]domain.Venue, error)
}

// PushTokenUseCases: registro dos aparelhos que recebem notificações.
type PushTokenUseCases interface {
	Register(ctx context.Context, userID, token string) error
	Unregister(ctx context.Context, userID, token string) error
}
