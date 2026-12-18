CREATE TABLE IF NOT EXISTS musicians (
    id SERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    artist_name TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE, 
    balance NUMERIC(18, 2) NOT NULL DEFAULT 0,
    monthly_fee NUMERIC(18, 2) NOT NULL CHECK (monthly_fee >= 0),
    telegram TEXT,
    other_contact TEXT,
    website_url TEXT,

    avatar_url TEXT,
    banner_url TEXT,
    
    description TEXT,

    instagram_url TEXT,
    tiktok_url TEXT,
    youtube_url TEXT,
    vk_url TEXT,
    telegram_url TEXT,
    twitch_url TEXT,
    max_url TEXT,
    rutube_url TEXT,
    dontion_url TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    deleted_at TIMESTAMPTZ
);
