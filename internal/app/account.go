package app

import (
	"context"
	"fmt"
	"time"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

// AccountService cuida do perfil, da senha e da exclusão de conta.
type AccountService struct {
	users  ports.UserRepository
	hasher ports.PasswordHasher
	tokens ports.TokenIssuer
	events *EventService
	now    func() time.Time
}

func NewAccountService(users ports.UserRepository, hasher ports.PasswordHasher, tokens ports.TokenIssuer,
	events *EventService, now func() time.Time) *AccountService {
	return &AccountService{users: users, hasher: hasher, tokens: tokens, events: events, now: now}
}

// UpdateProfile altera nome, gênero e/ou categoria. Mudanças de gênero/categoria são
// recusadas se deixarem o jogador incompatível com algum jogo futuro em que está inscrito.
func (s *AccountService) UpdateProfile(ctx context.Context, userID string, upd domain.UserUpdate) (domain.User, error) {
	before, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}
	after, err := before.WithUpdate(upd)
	if err != nil {
		return domain.User{}, err
	}

	if after.Gender != before.Gender || after.Category != before.Category {
		active, err := s.events.ActiveRegistrations(ctx, userID)
		if err != nil {
			return domain.User{}, err
		}
		for _, ev := range active {
			if !ev.AcceptsProfileChange(before, after) {
				field := "category"
				if after.Gender != before.Gender {
					field = "gender"
				}
				return domain.User{}, &domain.ValidationError{Fields: map[string]string{
					field: fmt.Sprintf("incompatível com o jogo de %s em que você está inscrito; saia dele antes de alterar",
						ev.StartsAt.Format("02/01")),
				}}
			}
		}
	}

	if err := s.users.Update(ctx, after); err != nil {
		return domain.User{}, err
	}
	return after, nil
}

func (s *AccountService) checkPassword(ctx context.Context, userID, password, field string) (domain.User, error) {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}
	if s.hasher.Compare(u.PasswordHash, password) != nil {
		return domain.User{}, &domain.ValidationError{Fields: map[string]string{field: "senha incorreta"}}
	}
	return u, nil
}

// ChangePassword troca a senha. Tokens emitidos antes deixam de valer (outros aparelhos
// precisam entrar de novo); o token retornado é para o aparelho que fez a troca.
func (s *AccountService) ChangePassword(ctx context.Context, userID, current, next string) (string, error) {
	if err := domain.ValidateNewPassword(next); err != nil {
		return "", err
	}
	if _, err := s.checkPassword(ctx, userID, current, "current_password"); err != nil {
		return "", err
	}
	hash, err := s.hasher.Hash(next)
	if err != nil {
		return "", fmt.Errorf("gerar hash da senha: %w", err)
	}
	if err := s.users.UpdatePassword(ctx, userID, hash, s.now()); err != nil {
		return "", err
	}
	token, err := s.tokens.Issue(userID)
	if err != nil {
		return "", fmt.Errorf("emitir token: %w", err)
	}
	return token, nil
}

// DeleteAccount exclui a conta após confirmar a senha: cancela os eventos futuros que
// o usuário criou, retira-o dos jogos futuros e anonimiza seus dados.
func (s *AccountService) DeleteAccount(ctx context.Context, userID, password string) error {
	u, err := s.checkPassword(ctx, userID, password, "password")
	if err != nil {
		return err
	}
	if err := s.events.WithdrawUser(ctx, u); err != nil {
		return err
	}
	return s.users.Anonymize(ctx, userID)
}
