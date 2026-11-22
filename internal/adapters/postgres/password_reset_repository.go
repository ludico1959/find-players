package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"find-players/internal/domain"
)

type PasswordResetRepository struct {
	pool *pgxpool.Pool
}

func NewPasswordResetRepository(pool *pgxpool.Pool) *PasswordResetRepository {
	return &PasswordResetRepository{pool: pool}
}

func (r *PasswordResetRepository) Find(ctx context.Context, userID string) (domain.PasswordReset, error) {
	return r.scan(r.pool.QueryRow(ctx, `
		SELECT user_id, code_hash, attempts, expires_at, created_at
		FROM password_resets WHERE user_id = $1`, userID))
}

// Save substitui o pedido anterior do usuário (novo código, tentativas zeradas).
func (r *PasswordResetRepository) Save(ctx context.Context, p domain.PasswordReset) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO password_resets (user_id, code_hash, attempts, expires_at, created_at)
		VALUES ($1, $2, 0, $3, $4)
		ON CONFLICT (user_id) DO UPDATE
		SET code_hash = EXCLUDED.code_hash, attempts = 0,
		    expires_at = EXCLUDED.expires_at, created_at = EXCLUDED.created_at`,
		p.UserID, p.CodeHash, p.ExpiresAt, p.CreatedAt)
	if err != nil {
		return fmt.Errorf("salvar pedido de recuperação: %w", err)
	}
	return nil
}

// UseAttempt incrementa as tentativas num único UPDATE: o banco serializa tentativas
// simultâneas, então nunca passam de maxAttempts.
func (r *PasswordResetRepository) UseAttempt(ctx context.Context, userID string, maxAttempts int) (domain.PasswordReset, error) {
	return r.scan(r.pool.QueryRow(ctx, `
		UPDATE password_resets SET attempts = attempts + 1
		WHERE user_id = $1 AND attempts < $2
		RETURNING user_id, code_hash, attempts, expires_at, created_at`, userID, maxAttempts))
}

func (r *PasswordResetRepository) Delete(ctx context.Context, userID string) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM password_resets WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("remover pedido de recuperação: %w", err)
	}
	return nil
}

func (r *PasswordResetRepository) scan(row pgx.Row) (domain.PasswordReset, error) {
	var p domain.PasswordReset
	err := row.Scan(&p.UserID, &p.CodeHash, &p.Attempts, &p.ExpiresAt, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PasswordReset{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.PasswordReset{}, fmt.Errorf("pedido de recuperação: %w", err)
	}
	return p, nil
}
