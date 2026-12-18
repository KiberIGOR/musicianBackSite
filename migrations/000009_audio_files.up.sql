CREATE TABLE IF NOT EXISTS audio_files (
    id BIGSERIAL PRIMARY KEY,
    status VARCHAR(30) NOT NULL, -- Pending / Processing / Ready / Failed / Deleting / Deleted
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		locked_at TIMESTAMPTZ,
		original_s3_key TEXT,
		s3_key TEXT,
		song_limiting INTEGER NOT NULL,
		song_id INTEGER REFERENCES songs(id) ON DELETE SET NULL,
		musician_id INTEGER REFERENCES musicians(id),
		error TEXT
);