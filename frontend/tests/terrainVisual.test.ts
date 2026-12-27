import test from 'node:test';
import assert from 'node:assert/strict';
import { AssetKey } from '../src/game/assets';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { resolveTerrainVisual } from '../src/game/world/terrainVisual';
import { TileType } from '../src/game/world/tiles';
import { GRASS_TONES, grassTone, variation } from '../src/game/visual/variation';

test('seed 1, tile 39,37 needs two opposite shore tips', () => {
  const world = new ChunkWorld(1);
  assert.deepEqual(resolveTerrainVisual(world, 39, 37), {
    key: AssetKey.ShoreCornerInner, angle: 0, extraTips: [180],
  });
});

test('all 256 land masks draw precisely the exposed diagonal tips', () => {
  const world = new ChunkWorld(1);
  const ring = [[-1,-1],[0,-1],[1,-1],[1,0],[1,1],[0,1],[-1,1],[-1,0]];
  for (let mask = 0; mask < 256; mask++) {
    const land = (i: number) => Boolean(mask & (1 << (i % 8)));
    ring.forEach(([x,y], i) => {
      world.applyCell({ x, y, layers: { terrain: land(i) ? TileType.Grass : TileType.Water } });
    });
    world.applyCell({ x: 0, y: 0, layers: { terrain: TileType.Water } });
    const visual = resolveTerrainVisual(world, 0, 0);
    const expected = [0, 2, 4, 6]
      .filter(i => land(i) && !land(i + 7) && !land(i + 1))
      .map(i => i * 45);
    const tips = visual.key === AssetKey.ShoreCornerInner ? [visual.angle] : [];
    assert.deepEqual(tips.concat(visual.extraTips ?? []), expected, 'mask ' + mask);
  }
});

test('meadow tones are reproducible and vary gradually, including across negative chunks', () => {
  const tones = new Set<number>();
  for (let y = -40; y < 40; y++) {
    for (let x = -40; x < 40; x++) {
      const tone = grassTone(1, x, y);
      assert.ok(tone >= 0 && tone < GRASS_TONES);
      assert.ok(Math.abs(grassTone(1, x + 1, y) - tone) <= 2);
      assert.equal(variation(1, x, y), variation(1, x, y));
      tones.add(tone);
    }
  }
  assert.equal(tones.size, GRASS_TONES);
});

test('channel and end textures face the actual openings, including at the origin seam', () => {
  const world = new ChunkWorld(42, 16, 3);
  const directions = [[0,1],[-1,0],[0,-1],[1,0]];
  world.applyCell({x:0,y:0,layers:{terrain:TileType.Water}});
  for (const openings of [[], [0], [1], [2], [3], [0,2], [1,3]]) {
    directions.forEach(([x,y], i) => world.applyCell({
      x, y, layers: {terrain: openings.includes(i) ? TileType.Water : TileType.Stone},
    }));
    const key = [AssetKey.ShorePool, AssetKey.ShoreEnd, AssetKey.ShoreChannel][openings.length];
    assert.deepEqual(resolveTerrainVisual(world, 0, 0), {key, angle:(openings[0] ?? 0)*90});
  }
});
