package repository

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

type SystemRepo struct {
	pool *pgxpool.Pool
}

func NewSystemRepo(pool *pgxpool.Pool) *SystemRepo {
	return &SystemRepo{pool: pool}
}
