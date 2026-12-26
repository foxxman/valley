-- A bag may have no slots after a transfer or placement. Its version must survive.
CREATE TABLE inventory_versions (
    game_id UUID NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    revision BIGINT NOT NULL CHECK (revision > 0),
    PRIMARY KEY (game_id, player_id)
);
