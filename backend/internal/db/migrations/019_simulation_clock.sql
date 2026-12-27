CREATE TABLE simulation_clocks (
    game_id uuid PRIMARY KEY REFERENCES games(id) ON DELETE CASCADE,
    elapsed_ms bigint NOT NULL CHECK (elapsed_ms >= 0)
);
