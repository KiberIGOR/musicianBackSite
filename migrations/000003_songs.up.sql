CREATE TABLE IF NOT EXISTS songs (
    id SERIAL PRIMARY KEY,
		feat TEXT,
		song_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    released_at DATE NOT NULL,
		avatar_url TEXT,
		song_url TEXT,
		clip_url TEXT,
		song_text TEXT,
		bandlink_url TEXT,

		is_published BOOLEAN NOT NULL DEFAULT FALSE,
    musician_id INTEGER REFERENCES musicians(id) ON DELETE CASCADE
);
