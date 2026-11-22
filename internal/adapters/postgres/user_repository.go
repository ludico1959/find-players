package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"find-players/internal/domain"
)

const uniqueViolation = "23505"

type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

func (r *UserRepository) Create(ctx context.Context, u *domain.User) error {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash, gender, category)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`,
		u.Name, u.Email, u.PasswordHash, u.Gender, u.Category,
	).Scan(&u.ID, &u.CreatedAt)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "users_email_unique" {
		return domain.ErrEmailTaken
	}
	if err != nil {
		return fmt.Errorf("inserir usuário: %w", err)
	}
	return nil
}

// Contas excluídas (deleted_at preenchido) nunca são retornadas.
const selectUser = `SELECT id, name, email, password_hash, gender, category, created_at, password_changed_at FROM users WHERE deleted_at IS NULL`

func (r *UserRepository) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	return r.findOne(ctx, selectUser+` AND lower(email) = lower($1)`, email)
}

func (r *UserRepository) FindByID(ctx context.Context, id string) (domain.User, error) {
	return r.findOne(ctx, selectUser+` AND id = $1`, id)
}

func (r *UserRepository) Update(ctx context.Context, u domain.User) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE users SET name = $2, gender = $3, category = $4, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL`, u.ID, u.Name, u.Gender, u.Category)
	if err != nil {
		return fmt.Errorf("atualizar usuário: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *UserRepository) UpdatePassword(ctx context.Context, id, passwordHash string, changedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE users SET password_hash = $2, password_changed_at = $3, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL`, id, passwordHash, changedAt)
	if err != nil {
		return fmt.Errorf("atualizar senha: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Anonymize apaga os dados pessoais e libera o email para um novo cadastro.
// O registro permanece para manter o histórico dos jogos passados.
func (r *UserRepository) Anonymize(ctx context.Context, id string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE users
			SET name = 'Usuário removido',
			    email = 'deleted-' || id::text || '@deleted.invalid',
			    password_hash = '',
			    deleted_at = now(), updated_at = now()
			WHERE id = $1 AND deleted_at IS NULL`, id)
		if err != nil {
			return fmt.Errorf("anonimizar usuário: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM push_tokens WHERE user_id = $1`, id); err != nil {
			return fmt.Errorf("remover tokens: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM waitlist WHERE user_id = $1`, id); err != nil {
			return fmt.Errorf("remover listas de espera: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM password_resets WHERE user_id = $1`, id); err != nil {
			return fmt.Errorf("remover pedidos de recuperação: %w", err)
		}
		return nil
	})
}

func (r *UserRepository) findOne(ctx context.Context, query string, arg any) (domain.User, error) {
	var u domain.User
	var changed *time.Time
	err := r.pool.QueryRow(ctx, query, arg).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Gender, &u.Category, &u.CreatedAt, &changed,
	)
	if changed != nil {
		u.PasswordChangedAt = *changed
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("buscar usuário: %w", err)
	}
	return u, nil
}
