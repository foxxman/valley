import { TileType } from '../tiles';

// Mirrored in worldgen/v2.go. Integer lattice samples and dyadic
// interpolation keep threshold decisions identical on both runtimes.
export function sample(seed: number, x: number, y: number): number {
  let h = seed ^ Math.imul(x, 0x9e3779b1) ^ Math.imul(y, 0x85ebca77);
  h = Math.imul(h ^ (h >>> 16), 0x7feb352d);
  h = Math.imul(h ^ (h >>> 15), 0x846ca68b);
  return ((h ^ (h >>> 16)) & 2047) - 1024;
}

function fade(t: number): number {
  return Math.round(t * t * (3 - 2 * t) * 1024);
}

export function noise(seed: number, x: number, y: number, size: number): number {
  const i = Math.floor(x / size);
  const j = Math.floor(y / size);
  const u = fade(x / size - i);
  const v = fade(y / size - j);
  const a = sample(seed, i, j) * (1024 - u) + sample(seed, i + 1, j) * u;
  const b = sample(seed, i, j + 1) * (1024 - u) + sample(seed, i + 1, j + 1) * u;
  return Math.floor((a * (1024 - v) + b * v) / 1048576);
}

// Trace two independent families of contours. A separate field controls
// width and tapers branches to zero. Lakes fill low ground across both.
function waterAt(seed: number, x: number, y: number): boolean {
  seed = Math.imul(seed, 0x27d4eb2d);
  const distance = Math.max(Math.abs(x - 8), Math.abs(y - 8));
  if (distance <= 4) return false;
  const pad = Math.max(0, 12 - distance) * 100;
  const u = x + noise(seed + 1, x, y, 32) / 64 + noise(seed + 2, x, y, 8) / 512;
  const v = y + noise(seed + 3, x, y, 32) / 64 + noise(seed + 4, x, y, 8) / 512;
  const basin = noise(seed + 5, u, v, 64) + Math.floor(noise(seed + 6, u, v, 16) / 3);
  if (basin < -685 - pad) return true;

  const width = 48 + Math.floor(noise(seed + 7, x, y, 64) / 9) - pad;
  const main = noise(seed + 8, u, v, 64) + Math.floor(noise(seed + 9, u, v, 32) / 4);
  if (width > 0 && Math.abs(main) < Math.max(48, width)) return true;
  const branch = noise(seed + 10, u, v, 64);
  const side = Math.floor(noise(seed + 11, x, y, 64) / 10) - pad;
  return side > 0 && Math.abs(branch) < Math.max(45, side);
}

// Sample a halo so majority filtering never depends on loaded neighbors.
export function fillWater(tiles: TileType[], seed: number, left: number, top: number, size: number): Uint8Array {
  const interior = new Uint8Array(tiles.length);
  const stride = size + 2;
  const mask = new Uint8Array(stride * stride);
  for (let i = 0; i < mask.length; i++) {
    mask[i] = Number(waterAt(seed, left + i % stride - 1, top + Math.floor(i / stride) - 1));
  }
  for (let i = 0; i < tiles.length; i++) {
    const center = (Math.floor(i / size) + 1) * stride + i % size + 1;
    let count = 0;
    for (let j = center - stride; j <= center + stride; j += stride) {
      count += mask[j - 1]! + mask[j]! + mask[j + 1]!;
    }
    if (count >= 5) tiles[i] = TileType.Water;
    // Nine wet samples guarantee at least six for every cardinal neighbor.
    if (count === 9) interior[i] = 1;
  }
  return interior;
}
