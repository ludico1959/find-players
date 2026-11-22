package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"find-players/internal/domain"
)

type VenueRepository struct {
	pool *pgxpool.Pool
}

func NewVenueRepository(pool *pgxpool.Pool) *VenueRepository {
	return &VenueRepository{pool: pool}
}

const selectVenue = `SELECT id, name, address, neighborhood, city, active FROM venues`

func (r *VenueRepository) List(ctx context.Context) ([]domain.Venue, error) {
	rows, err := r.pool.Query(ctx, selectVenue+` WHERE active ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("listar locais: %w", err)
	}
	defer rows.Close()
	venues := []domain.Venue{}
	for rows.Next() {
		var v domain.Venue
		if err := rows.Scan(&v.ID, &v.Name, &v.Address, &v.Neighborhood, &v.City, &v.Active); err != nil {
			return nil, fmt.Errorf("ler local: %w", err)
		}
		venues = append(venues, v)
	}
	return venues, rows.Err()
}

func (r *VenueRepository) FindByID(ctx context.Context, id string) (domain.Venue, error) {
	var v domain.Venue
	err := r.pool.QueryRow(ctx, selectVenue+` WHERE id = $1`, id).
		Scan(&v.ID, &v.Name, &v.Address, &v.Neighborhood, &v.City, &v.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Venue{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Venue{}, fmt.Errorf("buscar local: %w", err)
	}
	return v, nil
}
