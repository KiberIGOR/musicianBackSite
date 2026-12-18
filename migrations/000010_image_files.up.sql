CREATE TABLE IF NOT EXISTS image_files (
    id BIGSERIAL PRIMARY KEY,
    status VARCHAR(30) NOT NULL, -- Pending/ Used / Deleting / Deleted
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		s3_key TEXT,
		image_url TEXT,
		musician_id INTEGER REFERENCES musicians(id)
);