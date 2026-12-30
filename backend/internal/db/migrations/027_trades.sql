CREATE TABLE trades (
    id text PRIMARY KEY,
    game_id uuid NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    participants uuid[] NOT NULL,
    offers jsonb NOT NULL,
    completed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX trades_history ON trades(game_id, completed_at);
