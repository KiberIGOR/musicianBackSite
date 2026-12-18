package repository

import (
	"context"
	"errors"

	"github.com/KiberIGOR/musicianBackSite/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrConflict          = errors.New("conflict")
	ErrNotFound          = errors.New("not found")
	ErrForeignKey        = errors.New("foreign key violation")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrNotImplemented    = errors.New("function not implemented")
)

const uniqueViolation = "23505"

type UserRepo struct {
	pool *pgxpool.Pool
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{pool: pool}
}

func (r *UserRepo) Create(ctx context.Context, login, passwordHash, role string, musicianID int) (int, error) {
	var id int
	err := r.pool.QueryRow(ctx,
		`INSERT INTO users (login, password_hash, role, musician_id) VALUES ($1, $2, $3, NULLIF($4, 0)) RETURNING id`,
		login, passwordHash, role, musicianID,
	).Scan(&id)
	if err != nil {
		return 0, mapUserWriteError(err)
	}
	return id, nil
}

func (r *UserRepo) GetByLogin(ctx context.Context, login string) (*model.User, error) {
	var user model.User
	var musicianID *int
	err := r.pool.QueryRow(ctx,
		`SELECT id, login, password_hash, role, musician_id
		 FROM users
		 WHERE login = $1 AND deleted_at IS NULL`,
		login,
	).Scan(&user.ID, &user.Login, &user.PasswordHash, &user.Role, &musicianID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if musicianID != nil {
		user.MusicianID = *musicianID
	}
	return &user, nil
}

func (r *UserRepo) GetByID(ctx context.Context, userID int) (*model.User, error) {
	var user model.User
	var musicianID *int
	err := r.pool.QueryRow(ctx,
		`SELECT id, login, password_hash, role, musician_id
		 FROM users
		 WHERE id = $1 AND deleted_at IS NULL`,
		userID,
	).Scan(&user.ID, &user.Login, &user.PasswordHash, &user.Role, &musicianID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if musicianID != nil {
		user.MusicianID = *musicianID
	}
	return &user, nil
}

func (r *UserRepo) ChangePassword(ctx context.Context, userID int, passwordHash string) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE users
		 SET password_hash = $2
		 WHERE id = $1 AND deleted_at IS NULL`,
		userID, passwordHash,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UserRepo) GetUsers(ctx context.Context) ([]model.UserResponse, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, login, role, musician_id
		 FROM users
		 WHERE deleted_at IS NULL
		 ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]model.UserResponse, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return users, nil
}

func (r *UserRepo) DeleteUser(ctx context.Context, userID int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE users
		 SET deleted_at = NOW()
		 WHERE id = $1 AND deleted_at IS NULL`,
		userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UserRepo) PatchUser(ctx context.Context, userID int, user model.UserResponse) (model.UserResponse, error) {
	updated, err := scanUser(r.pool.QueryRow(ctx,
		`UPDATE users
		 SET login = $2,
		     role = $3,
		     musician_id = NULLIF($4, 0)
		 WHERE id = $1 AND deleted_at IS NULL
		 RETURNING id, login, role, musician_id`,
		userID, user.Login, user.Role, user.MusicianID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.UserResponse{}, ErrNotFound
		}
		return model.UserResponse{}, mapUserWriteError(err)
	}
	return updated, nil
}

func scanUser(row pgx.Row) (model.UserResponse, error) {
	var user model.UserResponse
	var musicianID *int
	err := row.Scan(&user.ID, &user.Login, &user.Role, &musicianID)
	if err != nil {
		return model.UserResponse{}, err
	}
	if musicianID != nil {
		user.MusicianID = *musicianID
	}
	return user, nil
}

func mapUserWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case uniqueViolation:
			return ErrConflict
		case foreignKeyViolation:
			return ErrForeignKey
		}
	}
	return err
}
