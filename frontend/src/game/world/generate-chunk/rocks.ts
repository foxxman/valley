import { TileType } from '../tiles';
import { noise, sample } from './water';

// Independent from water and the decoration stream. Shared by adjacent
// chunks, with a wavelength of eight chunks.
export function rockiness(seed: number, cx: number, cy: number): number {
  return noise(seed ^ 0x51d7348d, cx + 0.5, cy + 0.5, 8);
}

// Each 2×2 block chooses an orientation for paired outcrops. The axis
// and bend are derived from the pair, never from which side loaded first.
export function placeRocks(tiles: TileType[], seed: number, cx: number, cy: number, size: number): void {
  const land = tiles.filter(t => t === TileType.Grass).length;
  const budget = Math.floor(land * 12 / 100);
  if (budget < 6) return;
  const region = rockiness(seed, cx, cy);
  const vertical = sample(seed ^ 0x83af, Math.floor(cx / 2), Math.floor(cy / 2)) < 0;
  const [a, b] = vertical ? [cy, cx] : [cx, cy];
  const pair = Math.floor(a / 2);
  const shared = sample(seed ^ 0x750ab2, pair, b);
  const pairRegion = vertical ? rockiness(seed, b, pair * 2) : rockiness(seed, pair * 2, b);
  const massif = shared > 925 && pairRegion > 100;
  const roll = (salt: number, range: number) =>
    (sample(seed ^ salt, cx, cy) + 1024) % range;
  if (!massif && roll(101, 100) >= 68 + Math.floor(region / 22)) return;

  const tier = roll(102, 100) + Math.floor(region / 32);
  const target = massif ? 30 : tier < 40 ? 6 + roll(103, 5)
    : tier < 90 ? 12 + roll(103, 9) : 24 + roll(103, 7);
  const shape = roll(104, 5);
  const rotation = roll(105, 4);
  const ox = 4 + roll(106, size - 8);
  const oy = 4 + roll(107, size - 8);
  const candidates: { index: number; score: number }[] = [];
  const protectedSpawn = (x: number, y: number) =>
    cx === 0 && cy === 0 && Math.max(Math.abs(x - 8), Math.abs(y - 8)) <= 3;

  for (let i = 0; i < tiles.length; i++) {
    const x = i % size;
    const y = Math.floor(i / size);
    if (tiles[i] !== TileType.Grass || protectedSpawn(x, y)) continue;
    if ((!massif || vertical) && (!x || x === size - 1)) continue;
    if ((!massif || !vertical) && (!y || y === size - 1)) continue;
    let u = x - ox;
    let v = y - oy;
    for (let r = 0; r < rotation; r++) [u, v] = [-v, u];
    let score: number;
    if (massif) {
      const along = (vertical ? y : x) + (a - 2 * pair - 1) * size;
      if (Math.abs(along) > 12) continue;
      const axis = 5 + shared % 6 + Math.floor((along * (shared % 3 - 1)) / 4);
      score = 12 * Math.abs((vertical ? x : y) - axis) + Math.abs(along);
    } else {
      const length = Math.abs(u);
      switch (shape) {
        case 0: score = 2 * (u * u + v * v); break; // cluster
        case 1: score = length * 3 + Math.abs(4 * v - u) * 3; break;
        case 2: score = length * 3 + Math.abs(8 * v - u * u) * 2; break;
        case 3: score = length * 3 + Math.abs(2 * Math.abs(v) - Math.max(0, u)) * 6; break;
        default: // broken ridge with a two-tile gap
          if (u === 0 || u === -1) continue;
          score = length * 3 + Math.abs(v) * 10;
      }
    }
    if (score <= 38) candidates.push({ index: i, score: score + roll(500 + i, 8) });
  }
  candidates.sort((a, b) => a.score - b.score || a.index - b.index);
  const core = candidates.slice(0, Math.min(budget, target));
  if (core.length < 6) return;
  for (const { index } of core) tiles[index] = TileType.Stone;

  // The outer corner is always open. Trim the lowest-ranked cells if
  // the ridge would seal off a pocket of land or water.
  while (!connected(tiles, size, core.length)) {
    tiles[core.pop()!.index] = TileType.Grass;
    if (core.length < 6) {
      for (const { index } of core) tiles[index] = TileType.Grass;
      return;
    }
  }

  // Cap the walkable fringe too, especially on small islands.
  let remaining = Math.floor(land / 4) - core.length;
  for (const { index } of core) {
    for (let dy = -1; dy <= 1; dy++) {
      for (let dx = -1; dx <= 1; dx++) {
        const x = index % size + dx;
        const y = Math.floor(index / size) + dy;
        if (x < 0 || x >= size || y < 0 || y >= size || protectedSpawn(x, y)) continue;
        const i = y * size + x;
        if (tiles[i] !== TileType.Grass || roll(900 + i, 4) === 0) continue;
        tiles[i] = TileType.StoneShards;
        if (--remaining === 0) return;
      }
    }
  }
}

function connected(tiles: TileType[], size: number, stones: number): boolean {
  const seen = new Uint8Array(tiles.length);
  const queue = [0];
  seen[0] = 1;
  function visit(i: number) {
    if (seen[i] || tiles[i] === TileType.Stone) return;
    seen[i] = 1;
    queue.push(i);
  }
  for (let n = 0; n < queue.length; n++) {
    const i = queue[n]!;
    if (i % size) visit(i - 1);
    if (i % size < size - 1) visit(i + 1);
    if (i >= size) visit(i - size);
    if (i + size < tiles.length) visit(i + size);
  }
  return queue.length + stones === tiles.length;
}
