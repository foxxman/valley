INSERT INTO items (slug, name, icon_key, description, max_stack) VALUES
    ('wood-axe', 'Деревянный топор', 'wood-axe', '+1 к урону по деревьям и деревянным постройкам.', 1),
    ('stone-axe', 'Каменный топор', 'stone-axe', '+3 к урону по деревьям и деревянным постройкам.', 1),
    ('wood-pickaxe', 'Деревянная кирка', 'wood-pickaxe', '+1 к урону по камню.', 1),
    ('stone-pickaxe', 'Каменная кирка', 'stone-pickaxe', '+3 к урону по камню.', 1);

CREATE TABLE player_equipment (
    game_id UUID NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    slot TEXT NOT NULL CHECK (slot IN ('main_hand')),
    item_id UUID NOT NULL REFERENCES items (id),
    PRIMARY KEY (game_id, player_id, slot)
);
