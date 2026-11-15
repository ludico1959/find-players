package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"find-players/internal/domain"
)

type EventRepository struct {
	pool *pgxpool.Pool
}

func NewEventRepository(pool *pgxpool.Pool) *EventRepository {
	return &EventRepository{pool: pool}
}

// querier é satisfeito tanto pelo pool quanto por uma transação.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// selectEvents agrega as inscrições por gênero. $1 é o ID de quem consulta (pode ser NULL).
const selectEvents = `
SELECT e.id, e.creator_id, c.name, e.starts_at, e.category, e.gender, e.max_players,
       e.location, e.description, e.status, e.created_at, e.updated_at,
       COUNT(r.user_id) FILTER (WHERE ru.gender = 'masculino'),
       COUNT(r.user_id) FILTER (WHERE ru.gender = 'feminino'),
       COALESCE(array_agg(DISTINCT ru.category) FILTER (WHERE ru.category IS NOT NULL), '{}'),
       COALESCE(bool_or(r.user_id = $1::uuid), false)
FROM events e
JOIN users c ON c.id = e.creator_id
LEFT JOIN registrations r ON r.event_id = e.id
LEFT JOIN users ru ON ru.id = r.user_id`

const groupEvents = ` GROUP BY e.id, c.name ORDER BY e.starts_at, e.id`

func nullableUUID(id string) any {
	if id == "" {
		return nil
	}
	return id
}

func scanEvent(row pgx.Row) (domain.Event, error) {
	var e domain.Event
	var cats []string
	err := row.Scan(&e.ID, &e.CreatorID, &e.CreatorName, &e.StartsAt, &e.Category, &e.Gender,
		&e.MaxPlayers, &e.Location, &e.Description, &e.Status, &e.CreatedAt, &e.UpdatedAt,
		&e.MaleCount, &e.FemaleCount, &cats, &e.ViewerRegistered)
	for _, c := range cats {
		e.ParticipantCategories = append(e.ParticipantCategories, domain.Category(c))
	}
	return e, err
}

func findEvent(ctx context.Context, q querier, id, viewerID string) (domain.Event, error) {
	e, err := scanEvent(q.QueryRow(ctx, selectEvents+` WHERE e.id = $2`+groupEvents, nullableUUID(viewerID), id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Event{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Event{}, fmt.Errorf("buscar evento: %w", err)
	}
	return e, nil
}

func (r *EventRepository) FindByID(ctx context.Context, id, viewerID string) (domain.Event, error) {
	return findEvent(ctx, r.pool, id, viewerID)
}

func (r *EventRepository) Create(ctx context.Context, e *domain.Event, creatorJoins bool) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO events (creator_id, starts_at, category, gender, max_players, location, description, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id, created_at, updated_at`,
			e.CreatorID, e.StartsAt, e.Category, e.Gender, e.MaxPlayers, e.Location, e.Description, e.Status,
		).Scan(&e.ID, &e.CreatedAt, &e.UpdatedAt)
		if err != nil {
			return fmt.Errorf("inserir evento: %w", err)
		}
		if creatorJoins {
			if _, err := tx.Exec(ctx, `INSERT INTO registrations (event_id, user_id) VALUES ($1, $2)`, e.ID, e.CreatorID); err != nil {
				return fmt.Errorf("inscrever criador: %w", err)
			}
		}
		return nil
	})
}

func (r *EventRepository) List(ctx context.Context, f domain.EventFilter) ([]domain.Event, error) {
	args := []any{nullableUUID(f.ViewerID)}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}

	where := []string{
		"e.starts_at >= " + arg(f.From),
		"e.starts_at < " + arg(f.To),
	}
	if !f.IncludeCancelled {
		where = append(where, "e.status = 'open'")
	}
	if f.Category != "" {
		where = append(where, "e.category = "+arg(f.Category))
	}
	if f.Gender != "" {
		where = append(where, "e.gender = "+arg(f.Gender))
	}
	if f.CreatorID != "" {
		where = append(where, "e.creator_id = "+arg(f.CreatorID))
	}
	if f.ParticipantID != "" {
		where = append(where, "EXISTS (SELECT 1 FROM registrations p WHERE p.event_id = e.id AND p.user_id = "+arg(f.ParticipantID)+")")
	}

	query := selectEvents + " WHERE " + strings.Join(where, " AND ") + groupEvents + " LIMIT 500"
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listar eventos: %w", err)
	}
	defer rows.Close()

	events := []domain.Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("ler evento: %w", err)
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (r *EventRepository) ListParticipants(ctx context.Context, eventID string) ([]domain.Participant, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id, u.name, u.gender, u.category, r.created_at
		FROM registrations r JOIN users u ON u.id = r.user_id
		WHERE r.event_id = $1
		ORDER BY r.created_at, u.id`, eventID)
	if err != nil {
		return nil, fmt.Errorf("listar inscritos: %w", err)
	}
	defer rows.Close()

	ps := []domain.Participant{}
	for rows.Next() {
		var p domain.Participant
		if err := rows.Scan(&p.UserID, &p.Name, &p.Gender, &p.Category, &p.RegisteredAt); err != nil {
			return nil, fmt.Errorf("ler inscrito: %w", err)
		}
		ps = append(ps, p)
	}
	return ps, rows.Err()
}

// withLockedEvent abre uma transação, trava a linha do evento (SELECT ... FOR UPDATE)
// e carrega o evento com as contagens atuais. Outras transações que tentarem travar o
// mesmo evento esperam até esta terminar, o que serializa inscrições concorrentes.
func (r *EventRepository) withLockedEvent(ctx context.Context, id, viewerID string, fn func(pgx.Tx, domain.Event) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var locked string
		err := tx.QueryRow(ctx, `SELECT id FROM events WHERE id = $1 FOR UPDATE`, id).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("travar evento: %w", err)
		}
		ev, err := findEvent(ctx, tx, id, viewerID)
		if err != nil {
			return err
		}
		return fn(tx, ev)
	})
}

func (r *EventRepository) Update(ctx context.Context, id, viewerID string, mutate func(*domain.Event) error) error {
	return r.withLockedEvent(ctx, id, viewerID, func(tx pgx.Tx, ev domain.Event) error {
		if err := mutate(&ev); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE events
			SET starts_at = $2, category = $3, gender = $4, max_players = $5,
			    location = $6, description = $7, status = $8, updated_at = now()
			WHERE id = $1`,
			ev.ID, ev.StartsAt, ev.Category, ev.Gender, ev.MaxPlayers, ev.Location, ev.Description, ev.Status)
		if err != nil {
			return fmt.Errorf("atualizar evento: %w", err)
		}
		return nil
	})
}

func (r *EventRepository) Register(ctx context.Context, eventID, userID string, check func(domain.Event) error) error {
	return r.withLockedEvent(ctx, eventID, userID, func(tx pgx.Tx, ev domain.Event) error {
		if err := check(ev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO registrations (event_id, user_id) VALUES ($1, $2)`, eventID, userID); err != nil {
			return fmt.Errorf("inserir inscrição: %w", err)
		}
		return nil
	})
}

func (r *EventRepository) Unregister(ctx context.Context, eventID, userID string, check func(domain.Event) error) error {
	return r.withLockedEvent(ctx, eventID, userID, func(tx pgx.Tx, ev domain.Event) error {
		if err := check(ev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM registrations WHERE event_id = $1 AND user_id = $2`, eventID, userID); err != nil {
			return fmt.Errorf("remover inscrição: %w", err)
		}
		return nil
	})
}
