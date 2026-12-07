CREATE TABLE IF NOT EXISTS Transactions (
    Id BIGINT PRIMARY KEY,
    Amount NUMERIC(18, 2) NOT NULL CHECK (Amount >= 0),
    Type VARCHAR(30) NOT NULL, -- Deposit / Withdrawal
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		musician_id INTEGER REFERENCES musicians(id)
);