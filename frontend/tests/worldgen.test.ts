import { strictEqual } from 'node:assert';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { generateChunkTerrain } from '../src/game/world/generate-chunk';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { fillWater } from '../src/game/world/generate-chunk/water';
import { resolveTerrainVisual } from '../src/game/world/terrainVisual';
import { TileType } from '../src/game/world/tiles';

for (const version of [1, 2, 3]) test(`world v${version} matches shared Go/TS fixtures`, () => {
  const fixtures = JSON.parse(readFileSync(`../backend/internal/worldgen/testdata/v${version}.json`, 'utf8'));
  for (const { seed, cx, cy, sha256 } of fixtures) {
    const { tiles, trees, flora } = generateChunkTerrain(seed, cx, cy, 16, version);
    const cells = tiles.map((tile, i) => [tile, trees[i], flora[i] ?? '']);
    const actual = createHash('sha256').update(JSON.stringify(cells)).digest('hex');
    strictEqual(actual, sha256, `seed ${seed}, chunk (${cx}, ${cy})`);
  }
});

test('water matches one continuous field across negative and positive chunk boundaries', () => {
  const mask = Array(128 * 128).fill(TileType.Grass);
  fillWater(mask, 42, -64, -64, 128);
  const world = new ChunkWorld(42, 16, 2);
  let wet = 0;
  for (let i = mask.length - 1; i >= 0; i--) {
    const x = i % 128 - 64;
    const y = Math.floor(i / 128) - 64;
    const tile = world.getTileAt(x, y);
    strictEqual(tile === TileType.Water, mask[i] === TileType.Water);
    if (tile === TileType.Water) wet++;
    if (Math.max(Math.abs(x - 8), Math.abs(y - 8)) <= 1) strictEqual(tile, TileType.Grass);
  }
  strictEqual(wet > 1000, true);
  const restored = ChunkWorld.fromSnapshot(world.toSnapshot());
  strictEqual(restored.generatorVersion, 2);
  for (let x = 64; x < 160; x++) strictEqual(restored.getTileAt(x, 10), world.getTileAt(x, 10));
});

test('256 neighborhoods resolve to all 47 distinct shore configurations', () => {
  const visuals = new Set<string>();
  const world = new ChunkWorld(1);
  for (let mask = 0; mask < 256; mask++) {
    world.getTileAt = (x, y) => {
      const index = (y + 1) * 3 + x + 1;
      const land = index !== 4 && (mask & (1 << (index > 4 ? index - 1 : index)));
      return land ? TileType.Grass : TileType.Water;
    };
    visuals.add(JSON.stringify(resolveTerrainVisual(world, 0, 0)));
  }
  strictEqual(visuals.size, 47);
});
