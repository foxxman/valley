ALTER TABLE map_cells ADD COLUMN ripe_at_ms bigint;

-- Old flowers and berries both left NULL. Queue possible berry coordinates
-- once for verification against the game's versioned generator on first load.
UPDATE map_cells SET ripe_at_ms = 0
WHERE layer = 'flora' AND value IS NULL AND (x::bigint + 2::bigint*y) % 3 = 0;

CREATE INDEX map_cells_ripening ON map_cells(game_id, ripe_at_ms)
WHERE ripe_at_ms IS NOT NULL;
