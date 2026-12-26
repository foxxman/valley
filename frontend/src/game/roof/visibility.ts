import type { ChunkWorld } from '../world/chunkWorld';
import { isDoor, isWall } from '../world/features';
import { cardinal, cellKey, type Cell } from './plan';

type RoofMap = Pick<ChunkWorld, 'roofAt' | 'featureAt'>;

// In an exterior doorway reveal the room. At a shared threshold choose one
// room by the player's half of the open door tile; never reveal both.
export function currentRoom(world: RoofMap, pixelX: number, pixelY: number, size: number): Cell | null {
  const x = Math.floor(pixelX / size);
  const y = Math.floor(pixelY / size);
  if (world.roofAt(x, y)) return { x, y };
  const door = world.featureAt(x, y);
  if (!door?.endsWith('-open') || !isDoor(door)) return null;
  const vertical = door.includes('-v');
  const dx = vertical ? (pixelX / size - x < 0.5 ? -1 : 1) : 0;
  const dy = vertical ? 0 : (pixelY / size - y < 0.5 ? -1 : 1);
  if (world.roofAt(x + dx, y + dy)) return { x: x + dx, y: y + dy };
  if (world.roofAt(x - dx, y - dy)) return { x: x - dx, y: y - dy };
  return null;
}

// Only the server's roof cells count. Missing entries at the journal edge
// or an unrelated, unroofed extension must not cause a flood into open land.
export function revealedRoom(world: RoofMap, start: Cell | null): Set<string> {
  const revealed = new Set<string>();
  if (!start) return revealed;
  const cells = [start];
  revealed.add(cellKey(start.x, start.y));
  for (const { x, y } of cells) {
    for (const [dx, dy] of cardinal) {
      const nx = x + dx;
      const ny = y + dy;
      const key = cellKey(nx, ny);
      if (revealed.has(key) || !world.roofAt(nx, ny)) continue;
      revealed.add(key);
      cells.push({ x: nx, y: ny });
    }
  }
  return revealed;
}

// The core at (x, y + 1) is raised 44 px, covering the interior tile at
// (x, y). The upper row and side overhangs cover the walls. A shared beam
// belongs to the revealed room, so its doorway must stay visible.
export function roofSurface(roof: Iterable<Cell>, revealed: ReadonlySet<string>): Map<string, Cell> {
  const surface = new Map<string, Cell>();
  for (const { x, y } of roof) {
    if (revealed.has(cellKey(x, y))) continue;
    const sharedNorth = revealed.has(cellKey(x, y - 2));
    for (let dx = -1; dx <= 1; dx++) {
      const u = x + dx;
      if (dx !== 0 && (revealed.has(cellKey(u, y)) || revealed.has(cellKey(x + dx * 2, y)))) continue;
      surface.set(cellKey(u, y + 1), { x: u, y: y + 1 });
      if (!sharedNorth && !revealed.has(cellKey(u, y - 2))) {
        surface.set(cellKey(u, y), { x: u, y });
      }
    }
  }
  return surface;
}

export type Entrance = Cell & { edge: 'north' | 'west' | 'east'; open: boolean };

// A neighbor without a roof might still be an enclosed room. Only mark a
// threshold when its far side can reach the outside without crossing a door.
export function exteriorEntrances(
  world: Pick<ChunkWorld, 'roofCells' | 'wallBounds' | 'featureAt' | 'roofAt'>,
  revealed: ReadonlySet<string>,
): Entrance[] {
  const outside = new Map<string, boolean>();
  function reachesOutside(start: Cell): boolean {
    const box = world.wallBounds();
    const queue = [start];
    const seen = new Set([cellKey(start.x, start.y)]);
    let result = false;
    for (const { x, y } of queue) {
      const known = outside.get(cellKey(x, y));
      if (known !== undefined) {
        result = known;
        break;
      }
      if (x <= box.left || x >= box.right || y <= box.top || y >= box.bottom) {
        result = true;
        break;
      }
      for (const [dx, dy] of cardinal) {
        const nx = x + dx, ny = y + dy;
        const key = cellKey(nx, ny);
        if (seen.has(key)) continue;
        const feature = world.featureAt(nx, ny);
        if (isDoor(feature) || isWall(feature)) continue;
        seen.add(key);
        queue.push({ x: nx, y: ny });
      }
    }
    for (const key of seen) outside.set(key, result);
    return result;
  }

  const entrances: Entrance[] = [];
  for (const tile of world.roofCells()) {
    if (revealed.has(cellKey(tile.x, tile.y))) continue;
    for (const [dx, dy] of cardinal) {
      if (dy === 1) continue; // Front doors already show on the facade.
      const x = tile.x + dx, y = tile.y + dy;
      const door = world.featureAt(x, y);
      if (!door || !isDoor(door) || door.includes('-v') !== (dx !== 0)) continue;
      if (world.roofAt(x + dx, y + dy) || !reachesOutside({x:x + dx, y:y + dy})) continue;
      const edge = dx === 0 ? 'north' : dx < 0 ? 'west' : 'east';
      entrances.push({ x, y, edge, open: door.endsWith('-open') });
    }
  }
  return entrances;
}
