package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"find-players/internal/domain"
)

type PushTokenRepository struct {
	pool *pgxpool.Pool
}

func NewPushTokenRepository(pool *pgxpool.Pool) *PushTokenRepository {
	return &PushTokenRepository{pool: pool}
}

func (r *PushTokenRepository) Save(ctx context.Context, userID, token string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO push_tokens (token, user_id) VALUES ($1, $2)
		ON CONFLICT (token) DO UPDATE SET user_id = EXCLUDED.user_id, updated_at = now()`,
		token, userID)
	if err != nil {
		return fmt.Errorf("salvar token: %w", err)
	}
	return nil
}

func (r *PushTokenRepository) Delete(ctx context.Context, userID, token string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM push_tokens WHERE token = $1 AND user_id = $2`, token, userID)
	if err != nil {
		return fmt.Errorf("remover token: %w", err)
	}
	return nil
}

func (r *PushTokenRepository) DeleteTokens(ctx context.Context, tokens []string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM push_tokens WHERE token = ANY($1)`, tokens)
	if err != nil {
		return fmt.Errorf("remover tokens inválidos: %w", err)
	}
	return nil
}

func (r *PushTokenRepository) TokensForUsers(ctx context.Context, userIDs []string) ([]string, error) {
	return r.collect(ctx, `SELECT token FROM push_tokens WHERE user_id = ANY($1::uuid[])`, userIDs)
}

func (r *PushTokenRepository) TokensForAudience(ctx context.Context, a domain.Audience) ([]string, error) {
	genders := make([]string, len(a.Genders))
	for i, g := range a.Genders {
		genders[i] = string(g)
	}
	cats := make([]string, len(a.Categories))
	for i, c := range a.Categories {
		cats[i] = string(c)
	}
	return r.collect(ctx, `
		SELECT t.token FROM push_tokens t JOIN users u ON u.id = t.user_id
		WHERE u.gender = ANY($1) AND u.category = ANY($2) AND u.id IS DISTINCT FROM $3::uuid`,
		genders, cats, nullableUUID(a.ExcludeUserID))
}

func (r *PushTokenRepository) collect(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("buscar tokens: %w", err)
	}
	tokens, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("ler tokens: %w", err)
	}
	return tokens, nil
}
