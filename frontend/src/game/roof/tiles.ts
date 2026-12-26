import { cardinal, cellKey } from './plan';

const diagonals = [[1, -1], [1, 1], [-1, 1], [-1, -1]] as const;
const requiredSides = [3, 6, 12, 9]; // NE, SE, SW, NW
const frame = (mask: number) => 'roof/' + String(mask).padStart(3, '0');

// Diagonal bits are meaningful only where both neighboring edges exist.
export const roofFrames = Array.from({ length: 256 }, (_, i) => i)
  .filter(mask => requiredSides.every((sides, i) => !(mask & (16 << i)) || (mask & sides) === sides))
  .map(frame);

export function roofFrame(cover: Pick<ReadonlySet<string>, 'has'>, x: number, y: number): string {
  let mask = 0;
  cardinal.forEach(([dx, dy], i) => {
    if (cover.has(cellKey(x + dx, y + dy))) mask |= 1 << i;
  });
  diagonals.forEach(([dx, dy], i) => {
    const sides = requiredSides[i];
    if ((mask & sides) === sides && cover.has(cellKey(x + dx, y + dy))) mask |= 16 << i;
  });
  return frame(mask);
}
