CREATE TABLE IF NOT EXISTS monthly_fee_charges (
    musician_id INTEGER NOT NULL REFERENCES musicians(id),
    period      DATE NOT NULL,
    amount      NUMERIC(18, 2) NOT NULL CHECK (amount >= 0),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (musician_id, period)
);
