CREATE TABLE point_transactions (
    account_id INTEGER NOT NULL,
    transaction_id INTEGER NOT NULL CHECK (transaction_id > 0),
    run_id TEXT NOT NULL,
    occurred_at TEXT NOT NULL CHECK (length(occurred_at) > 0),
    kind TEXT NOT NULL CHECK (length(kind) > 0),
    amount_hundredths INTEGER NOT NULL,
    PRIMARY KEY (account_id, transaction_id),
    FOREIGN KEY (account_id, run_id) REFERENCES sync_runs
) STRICT;

CREATE INDEX transactions_by_date ON point_transactions(account_id, occurred_at);
