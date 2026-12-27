import assert from 'node:assert/strict';
import test from 'node:test';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { generateChunkTerrain as generate } from '../src/game/world/generate-chunk';
import { placeRocks, rockiness } from '../src/game/world/generate-chunk/rocks';
import { fillWater } from '../src/game/world/generate-chunk/water';
import { TileType as T, TILE_WALKABLE } from '../src/game/world/tiles';

const seeds = [0, 1, 42, 0xffffffff];

function neighbors(i: number, width: number) {
  return [i - 1, i + 1, i - width, i + width].filter(j =>
    j >= 0 && j < width * width && Math.abs(i % width - j % width) <= 1);
}

function component(start: number, width: number, canEnter: (i: number) => boolean) {
  const cells = new Set([start]);
  for (const i of cells) {
    for (const j of neighbors(i, width)) if (canEnter(j)) cells.add(j);
  }
  return cells;
}

test('v3 density limits, passable ground, decoration and regional distribution', () => {
  let land = 0, rocks = 0, gravel = 0, occupied = 0;
  const low: number[] = [], high: number[] = [];
  const sizes = new Set<number>();
  for (const seed of seeds) {
    for (let cx = -8; cx < 8; cx++) for (let cy = -8; cy < 8; cy++) {
      const { tiles, trees, flora } = generate(seed, cx, cy, 16, 3);
      const dry = tiles.filter(t => t !== T.Water).length;
      const n = tiles.filter(t => t === T.Stone).length;
      const d = tiles.filter(t => t === T.StoneShards).length;
      const where = JSON.stringify({ seed, cx, cy });
      assert.ok(n === 0 || n >= 6, where);
      assert.ok(100 * n <= 12 * dry && 4 * (n + d) <= dry, where);
      if (n) {
        assert.equal(component(0, 16, i => TILE_WALKABLE[tiles[i]]).size, 256 - n, where);
        occupied++;
        sizes.add(n);
      }
      const region = rockiness(seed, cx, cy);
      if (region < -250) low.push(n);
      if (region > 250) high.push(n);
      land += dry;
      rocks += n;
      gravel += d;
      for (const [i, t] of tiles.entries()) {
        assert.ok(!trees[i] || (t === T.Grass && !flora[i]), where);
        if (flora[i]) assert.equal(t, flora[i] === 'lily' ? T.Water : T.Grass, where);
        if (t === T.StoneShards) {
          assert.ok(tiles.some((v, j) => v === T.Stone && Math.abs(i % 16 - j % 16) <= 1 &&
            Math.abs((i >> 4) - (j >> 4)) <= 1), where);
        }
      }
    }
  }
  const mean = (list: number[]) => list.reduce((a,b) => a+b, 0) / list.length;
  assert.ok(mean(high) > 1.5 * mean(low));
  assert.ok(occupied > 550 && occupied < 800);
  assert.ok(rocks / land > 0.035 && rocks / land < 0.055);
  assert.ok((rocks + gravel) / land > 0.09 && (rocks + gravel) / land < 0.135);
  for (const n of [6, 10, 12, 20, 24, 30]) assert.ok(sizes.has(n));
});

test('no ridges on tiny islands, water-only chunks or a one-tile shoreline', () => {
  for (const dry of [0, 1, 16, 49]) {
    const tiles = Array.from({ length: 256 }, (_, i) => i < dry ? T.Grass : T.Water);
    const before = tiles.slice();
    placeRocks(tiles, 42, -10, 8, 16);
    assert.deepEqual(tiles, before);
  }
});

test('cross-border massifs continue horizontally and vertically, regardless of load order', () => {
  const a = new ChunkWorld(42, 16, 3), b = new ChunkWorld(42, 16, 3);
  let horizontal = false, vertical = false;
  for (const [x, y] of [[-10, 8], [-13, 2]]) {
    b.ensureChunk(x + 1, y);
    b.ensureChunk(x, y + 1);
    const first = a.ensureChunk(x, y).chunk;
    assert.deepEqual(first, b.ensureChunk(x, y).chunk);
    for (let i = 0; i < 16; i++) {
      if (first.tiles[i * 16 + 15] === T.Stone && a.getTileAt(x*16+16,y*16+i) === T.Stone) horizontal = true;
      if (first.tiles[240 + i] === T.Stone && a.getTileAt(x*16+i,y*16+16) === T.Stone) vertical = true;
    }
  }
  assert.ok(horizontal && vertical);
});

test('safe spawn, versions, shared seed, coordinate extremes, snapshot and mined stone', () => {
  for (const seed of seeds) for (const version of [1, 2, 3]) {
    const world = new ChunkWorld(seed, 16, version);
    const { tiles, trees, flora } = world.ensureChunk(0, 0).chunk;
    for (let y = 7; y <= 9; y++) for (let x = 7; x <= 9; x++) {
      const i = 16*y+x;
      assert.deepEqual([tiles[i], trees[i], flora[i]], [T.Grass, false, null]);
    }
    const copy = ChunkWorld.fromSnapshot(world.toSnapshot());
    for (const [x,y] of [[-1, -17],[-16, 16],[-2147483648, 2147483647]]) {
      assert.equal(copy.getTileAt(x, y), world.getTileAt(x, y));
    }
  }
  assert.throws(() => generate(42, 0, 0, 16, 99));
  assert.throws(() => generate(42, 0, 0, 8, 3));
  const world = new ChunkWorld(42, 16, 3);
  const i = world.ensureChunk(-10, 8).chunk.tiles.indexOf(T.Stone);
  assert.ok(i >= 0);
  const x = -160 + i % 16, y = 128 + (i >> 4);
  world.applyCell({ x, y, layers: { terrain: T.Grass } });
  world.releaseFarChunks(0, 0, 1);
  assert.equal(world.getTileAt(x,y), T.Grass);
  assert.equal(new ChunkWorld(42, 16, 3).getTileAt(x,y), T.Stone);
});

test('v3 preserves v2 water including seams, interior lilies and negative coordinates', () => {
  for (const seed of seeds) {
    const mask = Array(128**2).fill(T.Grass);
    fillWater(mask, seed, -64, -64, 128);
    for (let cy = -4; cy < 4; cy++) for (let cx = -4; cx < 4; cx++) {
      const older = generate(seed, cx, cy, 16, 2);
      const { tiles, flora } = generate(seed, cx, cy, 16, 3);
      for (let i = 0; i < 256; i++) {
        const at = (64 + cy*16 + (i >> 4))*128 + 64 + cx*16 + i%16;
        assert.equal(tiles[i] === T.Water, older.tiles[i] === T.Water);
        assert.equal(tiles[i] === T.Water, mask[at] === T.Water);
        if (flora[i] === 'lily') assert.ok(neighbors(at, 128).every(j => mask[j] === T.Water));
      }
    }
  }
});

// Count distinct wet runs around a square, only if connected to its center.
// This distinguishes real junctions from disconnected ponds in the same view.
test('water has dead ends, changing widths, splits, crossings and lakes with multiple arms', () => {
  const size = 512;
  const water = Array(size**2).fill(T.Grass);
  fillWater(water, 42, -256, -256, size);
  const arms = new Set<number>();
  let widened = false, throughLake = false;
  const side = 33;
  const rim: number[] = [];
  for (let i = 0; i < side-1; i++) rim.push(i);
  for (let i = 0; i < side-1; i++) rim.push(i*side+side-1);
  for (let i = 0; i < side-1; i++) rim.push(side*side-1-i);
  for (let i = 0; i < side-1; i++) rim.push((side-1-i)*side);
  for (let y = 16; y < size-16; y += 6) for (let x = 16; x < size-16; x += 6) {
    if (water[y*size+x] !== T.Water) continue;
    const wet = (i: number) => water[(y-16+Math.floor(i/side))*size+x-16+i%side] === T.Water;
    const body = component(16*side+16, side, wet);
    const firstDry = rim.findIndex(i => !body.has(i));
    if (firstDry < 0) continue;
    const widths: number[] = [];
    let width = 0;
    for (let i = 1; i <= rim.length; i++) {
      if (body.has(rim[(firstDry+i)%rim.length])) width++;
      else if (width) { widths.push(width); width = 0; }
    }
    if (body.size >= 40 && body.size < 450) arms.add(widths.length);
    if (widths.length === 2 && Math.min(...widths) <= 4 && Math.max(...widths) >= 9) widened = true;
    if (body.size > 550 && widths.length >= 2) throughLake = true;
  }
  for (const n of [1,2,3,4]) assert.ok(arms.has(n), 'missing water arms: ' + n);
  assert.ok(widened && throughLake);
});

test('different seeds produce different maps with small and large closed lakes', () => {
  const size = 512;
  const masks = seeds.map(seed => {
    const mask = Array(size**2).fill(T.Grass);
    fillWater(mask, seed, -256, -256, size);
    return mask;
  });
  let small = false, large = false;
  for (const mask of masks) {
    if (mask !== masks[0]) assert.notDeepEqual(mask, masks[0]);
    const seen = new Set<number>();
    for (let i = 0; i < mask.length; i++) {
      if (seen.has(i) || mask[i] !== T.Water) continue;
      const lake = component(i, size, j => mask[j] === T.Water);
      let closed = true;
      for (const j of lake) {
        seen.add(j);
        if (neighbors(j, size).length < 4) closed = false;
      }
      if (closed && lake.size >= 20 && lake.size <= 150) small = true;
      if (closed && lake.size >= 1000) large = true;
    }
  }
  assert.ok(small && large);
});
