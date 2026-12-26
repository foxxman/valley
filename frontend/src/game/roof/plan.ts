import type { ChunkWorld } from '../world/chunkWorld';
import { isDoor, isWall } from '../world/features';

export type Cell = { x: number; y: number };
export type RoofPlan = {
  cells: Cell[];
  unsupported: Cell[];
  error: 'roof_open' | 'roof_large' | 'roof_door' | 'roof_unsupported' | 'roof_covered' | null;
};

export const roomLimit = 256;
// Keep both walls visible even two chunks off the journal center at placement range.
export const spanLimit = 45;
export const supportRadius = 3;
export const cardinal = [[0, -1], [1, 0], [0, 1], [-1, 0]] as const;
export const cellKey = (x: number, y: number) => `${x},${y}`;

// Canonical wire format shared with mapstate.roofConfirmation. One entry
// per paid tile, relative to the target so even a 256-tile room fits in 4 KiB.
export function roofConfirmation(origin: Cell, cells: readonly Cell[]): string {
  return [...cells].sort((a, b) => a.x - b.x || a.y - b.y)
    .map(({x, y}) => cellKey(x - origin.x, y - origin.y)).join(';');
}

type RoofMap = Pick<ChunkWorld, 'wallBounds' | 'featureAt' | 'roofAt'>;

// A support outside this room cannot be nearer than its boundary wall.
// A fixed diamond is cheaper than comparing every cell to every support.
function supported(world: RoofMap, {x, y}: Cell): boolean {
  for (let dy = -supportRadius; dy <= supportRadius; dy++) {
    const span = supportRadius - Math.abs(dy);
    for (let dx = -span; dx <= span; dx++) {
      const feature = world.featureAt(x + dx, y + dy);
      if (feature === 'wood-post' || isWall(feature) || isDoor(feature)) return true;
    }
  }
  return false;
}

/** Preview the same orthogonal room and support radius checked on the server. */
export function planRoof(world: RoofMap, x: number, y: number): RoofPlan {
  const start = world.featureAt(x, y);
  const empty = { cells: [], unsupported: [] };
  if (isWall(start) || isDoor(start)) return { ...empty, error: 'roof_open' };
  if (world.roofAt(x, y)) return { ...empty, error: 'roof_covered' };

  const box = world.wallBounds();
  const cells = [{ x, y }];
  const seen = new Set([cellKey(x, y)]);
  let hasDoor = false;
  let left = x, right = x, top = y, bottom = y;
  for (const cell of cells) {
    if (cell.x <= box.left || cell.x >= box.right || cell.y <= box.top || cell.y >= box.bottom) {
      return { ...empty, error: 'roof_open' };
    }
    for (const [dx, dy] of cardinal) {
      const nx = cell.x + dx;
      const ny = cell.y + dy;
      const key = cellKey(nx, ny);
      if (seen.has(key)) continue;
      seen.add(key);
      const feature = world.featureAt(nx, ny);
      if (isDoor(feature)) {
        hasDoor = true;
        continue;
      }
      if (isWall(feature)) continue;
      if (world.roofAt(nx, ny)) return { ...empty, error: 'roof_covered' };
      left = Math.min(left, nx);
      right = Math.max(right, nx);
      top = Math.min(top, ny);
      bottom = Math.max(bottom, ny);
      if (cells.length >= roomLimit || right - left >= spanLimit || bottom - top >= spanLimit) {
        return { ...empty, error: 'roof_large' };
      }
      cells.push({ x: nx, y: ny });
    }
  }

  if (!hasDoor) return { cells, unsupported: [], error: 'roof_door' };
  const unsupported = cells.filter(cell => !supported(world, cell));
  return { cells, unsupported, error: unsupported.length ? 'roof_unsupported' : null };
}
