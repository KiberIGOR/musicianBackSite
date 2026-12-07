CREATE INDEX idx_users_musician_id
    ON users(musician_id);

CREATE INDEX idx_songs_musician_id
    ON songs(musician_id);

CREATE INDEX idx_videos_musician_id
    ON videos(musician_id);

CREATE INDEX idx_concerts_musician_id
    ON concerts(musician_id);

CREATE INDEX idx_musician_slug
    ON musicians(slug);