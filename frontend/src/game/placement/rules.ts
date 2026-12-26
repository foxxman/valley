import type { ChunkWorld } from '../world/chunkWorld';
import type { Position } from '../map/position';
import { TileType } from '../world/tiles';
import { FloraKind } from '../world/flora';

export const placementKey = 'placing';
export const placementChanged = 'placementChanged';
export const placementBridge = 'placementBridge';
export const radius = 2;
export const side = radius * 2 + 1;

export function moveIndex(index: number, code: string, count: number, columns: number): number {
  const changes: Record<string, number> = {
    ArrowLeft: index % columns ? -1 : 0,
    ArrowRight: index % columns === columns - 1 ? 0 : 1,
    ArrowUp: -columns,
    ArrowDown: columns,
  };
  const next = index + (changes[code] ?? 0);
  return next < 0 || next >= count ? index : next;
}

export function placementCells(world: ChunkWorld, player: Position, others: Position[], size: number) {
  const cx = Math.floor(player.x / size);
  const cy = Math.floor(player.y / size);
  const players = [player, ...others];
  return Array.from({ length: side * side }, (_, i) => {
    const x = cx + i % side - radius;
    const y = cy + Math.floor(i / side) - radius;
    const terrain = world.getTileAt(x, y);
    const flora = world.floraAt(x, y);
    const free = (x !== cx || y !== cy)
      && (terrain === TileType.Grass || terrain === TileType.StoneShards)
      && !world.hasTreeAt(x, y) && !world.featureAt(x, y)
      && (!flora || flora === FloraKind.Grass1)
      && !players.some(p => Math.abs(p.x / size - (x + 0.5)) <= 0.8 && Math.abs(p.y / size - (y + 0.5)) <= 0.8);
    return { x, y, free };
  });
}
