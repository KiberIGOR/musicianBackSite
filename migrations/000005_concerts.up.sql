CREATE TABLE IF NOT EXISTS concerts (
    id SERIAL PRIMARY KEY,
		is_url BOOLEAN,
		concert_url TEXT,
		concert_html TEXT,
		city TEXT NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		concert_date TIMESTAMPTZ,
		is_published BOOLEAN,

    musician_id INTEGER REFERENCES musicians(id) ON DELETE CASCADE
);