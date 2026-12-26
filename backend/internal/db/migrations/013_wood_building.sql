ALTER TABLE map_cells DROP CONSTRAINT map_cells_layer;
ALTER TABLE map_cells ADD CONSTRAINT map_cells_layer
    CHECK (layer IN ('terrain', 'tree', 'flora', 'feature', 'durability', 'floor'));

INSERT INTO items (slug, name, icon_key, description, max_stack) VALUES
    ('wood-wall', 'Деревянная стена', 'wood-wall', 'Соединяется с соседними стенами и дверями. Оставьте проём для двери.', 50),
    ('wood-floor', 'Деревянный пол', 'wood-floor', 'Настил из досок. Можно положить под мебель. R поворачивает доски.', 50),
    ('wood-door', 'Деревянная дверь', 'wood-door', 'Ставится между двумя стенами. Нажмите E рядом с дверью, чтобы открыть или закрыть её.', 1);
