-- Existing feature rows become empty chests without backfilling a second catalog.
CREATE TABLE chest_slots (
    game_id UUID NOT NULL,
    x INT NOT NULL,
    y INT NOT NULL,
    layer TEXT NOT NULL DEFAULT 'feature' CHECK (layer = 'feature'),
    slot_index SMALLINT NOT NULL CHECK (slot_index BETWEEN 0 AND 19),
    item_id UUID NOT NULL REFERENCES items(id),
    quantity INT NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (game_id, x, y, slot_index),
    FOREIGN KEY (game_id, x, y, layer)
        REFERENCES map_cells(game_id, x, y, layer) ON DELETE CASCADE
);
