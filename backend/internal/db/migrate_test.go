package db

import (
	"slices"
	"strings"
	"testing"
)

func TestMigrationFiles(t *testing.T) {
	names, err := migrationFiles()
	if err != nil {
		t.Fatalf("files: %v", err)
	}
	want := []string{
		"001_players.sql", "002_games.sql", "003_game_seed.sql", "004_inventory.sql",
		"005_map.sql", "006_durability.sql", "007_stone.sql", "008_chest.sql",
		"009_generator_version.sql", "010_player_positions.sql", "011_chest_slots.sql", "012_workbench.sql",
		"013_wood_building.sql", "014_floor_durability.sql", "015_roof.sql", "016_map_revision.sql", "017_inventory_version.sql", "018_equipment.sql", "019_simulation_clock.sql", "020_bridge.sql", "021_torch.sql", "022_rest.sql", "023_people.sql", "024_berry_regrowth.sql", "025_wheat.sql", "026_grain.sql", "027_trades.sql",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("names %v", names)
	}

	body, err := migrationsFS.ReadFile("migrations/001_players.sql")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	sqlText := string(body)
	required := []string{
		"CREATE TABLE players",
		"CREATE UNIQUE INDEX players_login_lower_idx ON players (lower(login))",
		"REFERENCES players (id) ON DELETE CASCADE",
		"token_hash TEXT NOT NULL UNIQUE",
	}
	for _, fragment := range required {
		if !strings.Contains(sqlText, fragment) {
			t.Fatalf("migration missing %q", fragment)
		}
	}

	games, err := migrationsFS.ReadFile("migrations/002_games.sql")
	if err != nil {
		t.Fatalf("read games: %v", err)
	}
	gamesSQL := string(games)
	for _, fragment := range []string{
		"CREATE TABLE games",
		"owner_id UUID NOT NULL REFERENCES players (id) ON DELETE CASCADE",
		"CONSTRAINT games_name_length CHECK (char_length(name) BETWEEN 1 AND 40)",
		"CREATE INDEX games_owner_id_idx ON games (owner_id)",
	} {
		if !strings.Contains(gamesSQL, fragment) {
			t.Fatalf("games migration missing %q", fragment)
		}
	}

	seed, err := migrationsFS.ReadFile("migrations/003_game_seed.sql")
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	seedSQL := string(seed)
	for _, fragment := range []string{
		"ADD COLUMN world_seed BIGINT NOT NULL DEFAULT 42",
		"CHECK (world_seed BETWEEN 0 AND 4294967295)",
		"ALTER COLUMN world_seed DROP DEFAULT",
	} {
		if !strings.Contains(seedSQL, fragment) {
			t.Fatalf("seed migration missing %q", fragment)
		}
	}

	inventory, err := migrationsFS.ReadFile("migrations/004_inventory.sql")
	if err != nil {
		t.Fatalf("read inventory: %v", err)
	}
	inventorySQL := string(inventory)
	for _, fragment := range []string{
		"CREATE TABLE items",
		"slug TEXT NOT NULL UNIQUE",
		"CONSTRAINT items_max_stack_range CHECK (max_stack BETWEEN 1 AND 999)",
		"CREATE TABLE inventory_slots",
		"game_id UUID NOT NULL REFERENCES games (id) ON DELETE CASCADE",
		"player_id UUID NOT NULL REFERENCES players (id) ON DELETE CASCADE",
		"item_id UUID NOT NULL REFERENCES items (id)",
		"PRIMARY KEY (game_id, player_id, slot_index)",
		"CONSTRAINT inventory_slots_index_range CHECK (slot_index BETWEEN 0 AND 19)",
		"CONSTRAINT inventory_slots_quantity_positive CHECK (quantity >= 1)",
	} {
		if !strings.Contains(inventorySQL, fragment) {
			t.Fatalf("inventory migration missing %q", fragment)
		}
	}

	journal, err := migrationsFS.ReadFile("migrations/005_map.sql")
	if err != nil {
		t.Fatalf("read map: %v", err)
	}
	journalSQL := string(journal)
	for _, fragment := range []string{
		"CREATE TABLE map_cells",
		"game_id UUID NOT NULL REFERENCES games (id) ON DELETE CASCADE",
		"value TEXT",
		"PRIMARY KEY (game_id, x, y, layer)",
		"CONSTRAINT map_cells_layer CHECK (layer IN ('terrain', 'tree', 'flora', 'feature'))",
		"('flower-0', 'Цветок I', 'flower-0', '', 99)",
		"('flower-1', 'Цветок II', 'flower-1', '', 99)",
		"('flower-2', 'Цветок III', 'flower-2', '', 99)",
		"('flower-3', 'Цветок IV', 'flower-3', '', 99)",
		"ON CONFLICT (slug) DO NOTHING",
	} {
		if !strings.Contains(journalSQL, fragment) {
			t.Fatalf("map migration missing %q", fragment)
		}
	}

	durability, err := migrationsFS.ReadFile("migrations/006_durability.sql")
	if err != nil {
		t.Fatalf("read durability: %v", err)
	}
	durabilitySQL := string(durability)
	for _, fragment := range []string{
		"ALTER TABLE map_cells DROP CONSTRAINT map_cells_layer",
		"CHECK (layer IN ('terrain', 'tree', 'flora', 'feature', 'durability'))",
		"('wood', 'Древесина', 'wood', '', 99)",
		"ON CONFLICT (slug) DO NOTHING",
	} {
		if !strings.Contains(durabilitySQL, fragment) {
			t.Fatalf("durability migration missing %q", fragment)
		}
	}

	stone, err := migrationsFS.ReadFile("migrations/007_stone.sql")
	if err != nil {
		t.Fatalf("read stone: %v", err)
	}
	stoneSQL := string(stone)
	for _, fragment := range []string{
		"('stone', 'Камень', 'stone', '', 99)",
		"ON CONFLICT (slug) DO NOTHING",
	} {
		if !strings.Contains(stoneSQL, fragment) {
			t.Fatalf("stone migration missing %q", fragment)
		}
	}

	chest, err := migrationsFS.ReadFile("migrations/008_chest.sql")
	if err != nil {
		t.Fatalf("read chest: %v", err)
	}
	chestSQL := string(chest)
	for _, fragment := range []string{
		"('chest', 'Сундук', 'chest', '', 1)",
		"ON CONFLICT (slug) DO NOTHING",
	} {
		if !strings.Contains(chestSQL, fragment) {
			t.Fatalf("chest migration missing %q", fragment)
		}
	}
}
