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
       v.id, v.name, v.address, v.neighborhood, v.city, v.active,
       e.description, e.status, e.cancel_reason, e.created_at, e.updated_at,
       COUNT(r.user_id) FILTER (WHERE ru.gender = 'masculino'),
       COUNT(r.user_id) FILTER (WHERE ru.gender = 'feminino'),
       COALESCE(array_agg(DISTINCT ru.category) FILTER (WHERE ru.category IS NOT NULL), '{}'),
       COALESCE(bool_or(r.user_id = $1::uuid), false),
       (SELECT COUNT(*) FROM waitlist w WHERE w.event_id = e.id),
       EXISTS (SELECT 1 FROM waitlist w WHERE w.event_id = e.id AND w.user_id = $1::uuid)
FROM events e
JOIN users c ON c.id = e.creator_id
JOIN venues v ON v.id = e.venue_id
LEFT JOIN registrations r ON r.event_id = e.id
LEFT JOIN users ru ON ru.id = r.user_id`

const groupEvents = ` GROUP BY e.id, c.name, v.id ORDER BY e.starts_at, e.id`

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
		&e.MaxPlayers, &e.Venue.ID, &e.Venue.Name, &e.Venue.Address, &e.Venue.Neighborhood, &e.Venue.City, &e.Venue.Active,
		&e.Description, &e.Status, &e.CancelReason, &e.CreatedAt, &e.UpdatedAt,
		&e.MaleCount, &e.FemaleCount, &cats, &e.ViewerRegistered, &e.WaitlistCount, &e.ViewerWaitlisted)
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
			INSERT INTO events (creator_id, starts_at, category, gender, max_players, venue_id, description, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id, created_at, updated_at`,
			e.CreatorID, e.StartsAt, e.Category, e.Gender, e.MaxPlayers, e.Venue.ID, e.Description, e.Status,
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
	if f.WaitlistUserID != "" {
		where = append(where, "EXISTS (SELECT 1 FROM waitlist w WHERE w.event_id = e.id AND w.user_id = "+arg(f.WaitlistUserID)+")")
	}
	if len(f.Genders) > 0 {
		where = append(where, "e.gender = ANY("+arg(toStrings(f.Genders))+")")
	}
	if len(f.Categories) > 0 {
		where = append(where, "e.category = ANY("+arg(toStrings(f.Categories))+")")
	}
	if f.VenueID != "" {
		where = append(where, "e.venue_id = "+arg(f.VenueID))
	}
	if f.Query != "" {
		// O texto do usuário vira um parâmetro (nunca SQL). %, _ e \ são escapados para
		// valerem como caracteres comuns no LIKE. Busca no local (nome, bairro, cidade) e na descrição.
		p := "unaccent(" + arg("%"+likeEscaper.Replace(f.Query)+"%") + ")"
		where = append(where, "(unaccent(v.name) ILIKE "+p+" OR unaccent(v.neighborhood) ILIKE "+p+
			" OR unaccent(v.city) ILIKE "+p+" OR unaccent(coalesce(e.description, '')) ILIKE "+p+")")
	}

	query := selectEvents + " WHERE " + strings.Join(where, " AND ") + groupEvents
	if f.Limit > 0 {
		query += " LIMIT " + arg(f.Limit)
	}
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

var likeEscaper = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

func toStrings[T ~string](vs []T) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = string(v)
	}
	return out
}

func (r *EventRepository) ListParticipants(ctx context.Context, eventID string) ([]domain.Participant, error) {
	return listParticipants(ctx, r.pool, eventID)
}

func (r *EventRepository) ListWaitlist(ctx context.Context, eventID string) ([]domain.WaitlistEntry, error) {
	return listWaitlist(ctx, r.pool, eventID)
}

func listParticipants(ctx context.Context, q querier, eventID string) ([]domain.Participant, error) {
	rows, err := q.Query(ctx, `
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

func listWaitlist(ctx context.Context, q querier, eventID string) ([]domain.WaitlistEntry, error) {
	rows, err := q.Query(ctx, `
		SELECT u.id, u.name, u.gender, u.category, w.created_at
		FROM waitlist w JOIN users u ON u.id = w.user_id
		WHERE w.event_id = $1
		ORDER BY w.created_at, u.id`, eventID)
	if err != nil {
		return nil, fmt.Errorf("listar lista de espera: %w", err)
	}
	defer rows.Close()

	wl := []domain.WaitlistEntry{}
	for rows.Next() {
		var w domain.WaitlistEntry
		if err := rows.Scan(&w.UserID, &w.Name, &w.Gender, &w.Category, &w.JoinedAt); err != nil {
			return nil, fmt.Errorf("ler lista de espera: %w", err)
		}
		wl = append(wl, w)
	}
	return wl, rows.Err()
}

// Mutate abre uma transação, trava a linha do evento (SELECT ... FOR UPDATE), carrega
// o estado completo e chama fn. Outras transações que tentarem travar o mesmo evento
// esperam esta terminar, o que serializa inscrições concorrentes. A Mutation devolvida
// por fn é aplicada na mesma transação.
func (r *EventRepository) Mutate(ctx context.Context, eventID string, fn func(*domain.EventState) (domain.Mutation, error)) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var locked string
		err := tx.QueryRow(ctx, `SELECT id FROM events WHERE id = $1 FOR UPDATE`, eventID).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("travar evento: %w", err)
		}

		ev, err := findEvent(ctx, tx, eventID, "")
		if err != nil {
			return err
		}
		ps, err := listParticipants(ctx, tx, eventID)
		if err != nil {
			return err
		}
		wl, err := listWaitlist(ctx, tx, eventID)
		if err != nil {
			return err
		}

		st := domain.NewEventState(ev, ps, wl)
		m, err := fn(st)
		if err != nil {
			return err
		}
		return applyMutation(ctx, tx, st.Event, m)
	})
}

func applyMutation(ctx context.Context, tx pgx.Tx, ev domain.Event, m domain.Mutation) error {
	if m.UpdateEvent {
		_, err := tx.Exec(ctx, `
			UPDATE events
			SET starts_at = $2, category = $3, gender = $4, max_players = $5, venue_id = $6,
			    description = $7, status = $8, cancel_reason = $9, updated_at = now()
			WHERE id = $1`,
			ev.ID, ev.StartsAt, ev.Category, ev.Gender, ev.MaxPlayers, ev.Venue.ID,
			ev.Description, ev.Status, ev.CancelReason)
		if err != nil {
			return fmt.Errorf("atualizar evento: %w", err)
		}
	}
	if len(m.RemoveRegistrations) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM registrations WHERE event_id = $1 AND user_id = ANY($2::uuid[])`, ev.ID, m.RemoveRegistrations); err != nil {
			return fmt.Errorf("remover inscrições: %w", err)
		}
	}
	if len(m.RemoveWaitlist) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM waitlist WHERE event_id = $1 AND user_id = ANY($2::uuid[])`, ev.ID, m.RemoveWaitlist); err != nil {
			return fmt.Errorf("remover da lista de espera: %w", err)
		}
	}
	// Inserções uma a uma com clock_timestamp() (que avança dentro da transação, ao contrário
	// de now()) para preservar a ordem de chegada quando vários são promovidos de uma vez.
	for _, uid := range m.AddRegistrations {
		if _, err := tx.Exec(ctx, `INSERT INTO registrations (event_id, user_id, created_at) VALUES ($1, $2, clock_timestamp())`, ev.ID, uid); err != nil {
			return fmt.Errorf("inserir inscrição: %w", err)
		}
	}
	for _, uid := range m.AddWaitlist {
		if _, err := tx.Exec(ctx, `INSERT INTO waitlist (event_id, user_id) VALUES ($1, $2)`, ev.ID, uid); err != nil {
			return fmt.Errorf("inserir na lista de espera: %w", err)
		}
	}
	return nil
}
