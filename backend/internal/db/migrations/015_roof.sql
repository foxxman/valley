ALTER TABLE map_cells DROP CONSTRAINT map_cells_layer;
ALTER TABLE map_cells ADD CONSTRAINT map_cells_layer
    CHECK (layer IN ('terrain', 'tree', 'flora', 'feature', 'durability', 'floor', 'floor_durability', 'roof', 'rubble'));

INSERT INTO items (slug, name, icon_key, description, max_stack) VALUES
    ('wood-post', 'Деревянный столб', 'wood-post', 'Поддерживает крышу на расстоянии до трёх клеток по горизонтали и вертикали.', 50),
    ('roof-tile', 'Черепица', 'roof-tile', 'Выберите клетку внутри помещения. На каждую клетку крыши нужна одна черепица.', 99);
