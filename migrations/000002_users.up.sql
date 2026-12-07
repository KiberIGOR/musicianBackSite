CREATE TABLE IF NOT EXISTS users (
    id SERIAL PRIMARY KEY,
    login TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    role TEXT NOT NULL CHECK (role IN ('MUSICIAN', 'ADMIN')),
    musician_id INTEGER REFERENCES musicians(id) ON DELETE CASCADE,

    deleted_at TIMESTAMPTZ
);
