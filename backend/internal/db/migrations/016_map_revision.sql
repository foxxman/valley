CREATE TABLE map_revisions (
    game_id uuid PRIMARY KEY REFERENCES games(id) ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision > 0)
);
