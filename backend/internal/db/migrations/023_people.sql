-- NPCs use the existing inventory, hand and bag locks. Their identities
-- belong to exactly one game, cannot sign in and disappear with that game.
ALTER TABLE players
    ADD COLUMN npc_game uuid REFERENCES games(id) ON DELETE CASCADE,
    ADD COLUMN npc_key text,
    ADD COLUMN npc_state jsonb,
    ADD CONSTRAINT npc_identity CHECK ((npc_game IS NULL AND npc_key IS NULL AND npc_state IS NULL)
        OR (npc_game IS NOT NULL AND npc_key IS NOT NULL AND npc_state IS NOT NULL AND password_hash = '!')),
    ADD UNIQUE(npc_game,npc_key);

CREATE TABLE bed_access (
    game_id uuid NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    x int NOT NULL, y int NOT NULL,
    owner_id uuid NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    public boolean NOT NULL DEFAULT false,
    occupant uuid REFERENCES players(id) ON DELETE SET NULL,
    PRIMARY KEY(game_id,x,y),
    UNIQUE(game_id,occupant)
);
