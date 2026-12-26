import { mixSeed } from '../../utils/rng';

// Finalize the coordinate hash before selecting variants; low bits of mixSeed
// alone repeat visibly along rows. Never consume the terrain generator's RNG.
export function variation(seed: number, x: number, y: number): number {
  let h = mixSeed(seed ^ 0x5d588b65, x, y);
  h = Math.imul(h ^ (h >>> 16), 0x7feb352d);
  h = Math.imul(h ^ (h >>> 15), 0x846ca68b);
  return (h ^ (h >>> 16)) >>> 0;
}

export const GRASS_TONES = 7;
export const VARIANTS = 8;

/** Bilinear value noise in world space keeps meadows continuous across chunks. */
export function grassTone(seed: number, x: number, y: number): number {
  const gx = x / 6;
  const gy = y / 6;
  const left = Math.floor(gx);
  const top = Math.floor(gy);
  const sample = (dx: number, dy: number) => variation(seed, left + dx, top + dy) / 2 ** 32;
  const row = (dy: number) => sample(0, dy) * (1 - (gx - left)) + sample(1, dy) * (gx - left);
  const value = row(0) * (1 - (gy - top)) + row(1) * (gy - top);
  return Math.floor(value * GRASS_TONES);
}
