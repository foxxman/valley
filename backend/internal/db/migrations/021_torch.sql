ALTER TABLE map_cells DROP CONSTRAINT map_cells_layer;
ALTER TABLE map_cells ADD CONSTRAINT map_cells_layer
    CHECK (layer IN ('terrain', 'tree', 'flora', 'feature', 'durability', 'floor', 'floor_durability', 'roof', 'rubble', 'torch'));

INSERT INTO items (slug, name, icon_key, description, max_stack) VALUES
('torch', 'Факел', 'torch', 'Горит постоянно. Возьмите в руку или поставьте на землю, пол, переднюю грань стены или столба. E — забрать.', 20);
