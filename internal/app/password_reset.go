package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"time"

	"find-players/internal/domain"
	"find-players/internal/ports"
)

// PasswordResetService implementa "esqueci minha senha": envia um código de 6 dígitos
// por email e troca a senha de quem apresentar o código certo dentro do prazo.
type PasswordResetService struct {
	users  ports.UserRepository
	resets ports.PasswordResetRepository
	mailer ports.Mailer
	hasher ports.PasswordHasher
	tokens ports.TokenIssuer
	now    func() time.Time
}

func NewPasswordResetService(users ports.UserRepository, resets ports.PasswordResetRepository, mailer ports.Mailer,
	hasher ports.PasswordHasher, tokens ports.TokenIssuer, now func() time.Time) *PasswordResetService {
	return &PasswordResetService{users: users, resets: resets, mailer: mailer, hasher: hasher, tokens: tokens, now: now}
}

// RequestPasswordReset responde igual para emails cadastrados ou não, para não revelar
// quem tem conta. Pedidos repetidos dentro de ResetResendCooldown não geram novo email.
func (s *PasswordResetService) RequestPasswordReset(ctx context.Context, email string) error {
	email = domain.NormalizeEmail(email)
	if email == "" || domain.HasControlChars(email, false) {
		return nil
	}
	u, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	now := s.now()
	prev, err := s.resets.Find(ctx, u.ID)
	switch {
	case err == nil && prev.RecentlySent(now):
		return nil
	case err != nil && !errors.Is(err, domain.ErrNotFound):
		return err
	}

	code, err := newResetCode()
	if err != nil {
		return err
	}
	if err := s.resets.Save(ctx, domain.PasswordReset{
		UserID: u.ID, CodeHash: hashResetCode(code), ExpiresAt: now.Add(domain.ResetCodeTTL), CreatedAt: now,
	}); err != nil {
		return err
	}
	if err := s.mailer.Send(ctx, domain.PasswordResetEmail(u, code)); err != nil {
		return fmt.Errorf("enviar email de recuperação: %w", err)
	}
	return nil
}

func (s *PasswordResetService) ResetPassword(ctx context.Context, email, code, newPassword string) (ports.AuthResult, error) {
	// A senha nova é validada primeiro: o erro não depende do email nem do código.
	if err := domain.ValidateNewPassword(newPassword); err != nil {
		return ports.AuthResult{}, err
	}
	email = domain.NormalizeEmail(email)
	if !domain.ValidResetCodeFormat(code) || domain.HasControlChars(email, false) {
		return ports.AuthResult{}, domain.ErrInvalidResetCode
	}
	u, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) {
		return ports.AuthResult{}, domain.ErrInvalidResetCode
	}
	if err != nil {
		return ports.AuthResult{}, err
	}

	// Cada tentativa é contada antes da comparação, de forma atômica no banco: tentativas
	// em paralelo não conseguem passar de ResetMaxAttempts.
	p, err := s.resets.UseAttempt(ctx, u.ID, domain.ResetMaxAttempts)
	if errors.Is(err, domain.ErrNotFound) {
		return ports.AuthResult{}, domain.ErrInvalidResetCode
	}
	if err != nil {
		return ports.AuthResult{}, err
	}
	if p.Expired(s.now()) || subtle.ConstantTimeCompare([]byte(p.CodeHash), []byte(hashResetCode(code))) != 1 {
		return ports.AuthResult{}, domain.ErrInvalidResetCode
	}

	hash, err := s.hasher.Hash(newPassword)
	if err != nil {
		return ports.AuthResult{}, fmt.Errorf("gerar hash da senha: %w", err)
	}
	if err := s.users.UpdatePassword(ctx, u.ID, hash, s.now()); err != nil {
		return ports.AuthResult{}, err
	}
	if err := s.resets.Delete(ctx, u.ID); err != nil {
		return ports.AuthResult{}, err
	}
	token, err := s.tokens.Issue(u.ID)
	if err != nil {
		return ports.AuthResult{}, fmt.Errorf("emitir token: %w", err)
	}
	u.PasswordHash = hash
	return ports.AuthResult{Token: token, User: u}, nil
}

// newResetCode gera um código de 6 dígitos com gerador criptográfico.
func newResetCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("gerar código: %w", err)
	}
	return fmt.Sprintf("%0*d", domain.ResetCodeDigits, n.Int64()), nil
}

// hashResetCode: o banco guarda só o hash, então quem lê o banco não vê códigos válidos.
func hashResetCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}
