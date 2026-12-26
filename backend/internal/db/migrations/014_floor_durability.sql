ALTER TABLE map_cells DROP CONSTRAINT map_cells_layer;
ALTER TABLE map_cells ADD CONSTRAINT map_cells_layer
    CHECK (layer IN ('terrain', 'tree', 'flora', 'feature', 'durability', 'floor', 'floor_durability'));
