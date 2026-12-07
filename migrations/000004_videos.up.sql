CREATE TABLE IF NOT EXISTS videos (
    id SERIAL PRIMARY KEY,
		video_url TEXT,
		video_name TEXT,
		avatar_url TEXT,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		is_published BOOLEAN,

    musician_id INTEGER REFERENCES musicians(id) ON DELETE CASCADE
);