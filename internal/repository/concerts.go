package repository

import (
	"context"
	"errors"
	"time"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ConcertsRepo struct {
	pool *pgxpool.Pool
}

func NewConcertsRepo(pool *pgxpool.Pool) *ConcertsRepo {
	return &ConcertsRepo{pool: pool}
}

const concertColumns = `id, COALESCE(is_url, FALSE), COALESCE(concert_url, ''),
	COALESCE(concert_html, ''), city, concert_date, COALESCE(is_published, FALSE)`

func scanConcert(row pgx.Row) (model.ConcertResponse, error) {
	var concert model.ConcertResponse
	var concertDate *time.Time
	err := row.Scan(
		&concert.ID,
		&concert.IsURL,
		&concert.ConcertURL,
		&concert.ConcertHTML,
		&concert.City,
		&concertDate,
		&concert.IsPublished,
	)
	if err != nil {
		return model.ConcertResponse{}, err
	}
	if concertDate != nil {
		concert.ConcertDate = *concertDate
	}
	return concert, nil
}

func (r *ConcertsRepo) GetConcerts(ctx context.Context, musicianID int, publishedOnly bool) ([]model.ConcertResponse, error) {
	query := `SELECT ` + concertColumns + `
		 FROM concerts
		 WHERE musician_id = $1`
	if publishedOnly {
		query += ` AND is_published IS TRUE`
	}
	query += ` ORDER BY concert_date DESC, id DESC`
	rows, err := r.pool.Query(ctx, query, musicianID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	concerts := make([]model.ConcertResponse, 0)
	for rows.Next() {
		concert, err := scanConcert(rows)
		if err != nil {
			return nil, err
		}
		concerts = append(concerts, concert)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return concerts, nil
}

func (r *ConcertsRepo) CreateConcert(ctx context.Context, musicianID int, concert model.ConcertRequest) (model.ConcertResponse, error) {
	created, err := scanConcert(r.pool.QueryRow(ctx,
		`INSERT INTO concerts (
			is_url, concert_url, concert_html, city, concert_date, is_published, musician_id
		) VALUES (
			$1, NULLIF($2, ''), NULLIF($3, ''), $4, $5, $6, $7
		) RETURNING `+concertColumns,
		concert.IsURL,
		concert.ConcertURL,
		concert.ConcertHTML,
		concert.City,
		concert.ConcertDate,
		concert.IsPublished,
		musicianID,
	))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
			return model.ConcertResponse{}, ErrNotFound
		}
		return model.ConcertResponse{}, err
	}
	return created, nil
}

func (r *ConcertsRepo) PatchConcert(ctx context.Context, musicianID int, concertID int, concert model.ConcertRequest) (model.ConcertResponse, error) {
	updated, err := scanConcert(r.pool.QueryRow(ctx,
		`UPDATE concerts
		 SET is_url = $3,
		     concert_url = NULLIF($4, ''),
		     concert_html = NULLIF($5, ''),
		     city = $6,
		     concert_date = $7,
		     is_published = $8
		 WHERE id = $1 AND musician_id = $2
		 RETURNING `+concertColumns,
		concertID,
		musicianID,
		concert.IsURL,
		concert.ConcertURL,
		concert.ConcertHTML,
		concert.City,
		concert.ConcertDate,
		concert.IsPublished,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ConcertResponse{}, ErrNotFound
		}
		return model.ConcertResponse{}, err
	}
	return updated, nil
}

func (r *ConcertsRepo) DeleteConcert(ctx context.Context, musicianID int, concertID int) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM concerts WHERE id = $1 AND musician_id = $2`,
		concertID, musicianID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
