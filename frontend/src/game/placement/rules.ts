import { footprintSize } from '../world/yard';
import { bridgeFrame, bridgeMask, bridgePlan } from '../world/bridge';
import { isWall, isDoor, supportsDoor } from '../world/features';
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

// Keep this traversal in sync with mapstate.clearRay. A diagonal may
// graze one wall, but must not pass between two touching walls.
export function clearPlacementPath(world: Pick<ChunkWorld, 'featureAt'>, x: number, y: number, toX: number, toY: number) {
  const blocked = (tx: number, ty: number) => {
    const feature = world.featureAt(tx, ty);
    return isWall(feature) || feature === 'wood-door' || feature === 'wood-door-v';
  };
  const dx = Math.abs(toX - x), dy = Math.abs(toY - y);
  const sx = Math.sign(toX - x), sy = Math.sign(toY - y);
  for (let ix = 0, iy = 0; x !== toX || y !== toY;) {
    const xCross = (2 * ix + 1) * dy;
    const yCross = (2 * iy + 1) * dx;
    if (xCross === yCross && blocked(x + sx, y) && blocked(x, y + sy)) return false;
    if (xCross <= yCross) { x += sx; ix++; }
    if (yCross <= xCross) { y += sy; iy++; }
    if ((x !== toX || y !== toY) && blocked(x, y)) return false;
  }
  return true;
}

export function placementCells(world: ChunkWorld, player: Position, others: Position[], size: number, kind = '') {
  const floor = kind === 'rug' || kind === 'wood-floor' || kind === 'wood-floor-v';
  const door = kind === 'wood-door' || kind === 'wood-door-v';
  const cx = Math.floor(player.x / size);
  const cy = Math.floor(player.y / size);
  const players = [player, ...others];
  return Array.from({ length: side * side }, (_, i) => {
    const x = cx + i % side - radius;
    const y = cy + Math.floor(i / side) - radius;
    if (!clearPlacementPath(world, cx, cy, x, y)) return {x, y, free: false};
    const feature = world.featureAt(x, y);
    const area = footprintSize(kind);
    if (area) {
      for (let dy=0;dy<area.height;dy++) for (let dx=0;dx<area.width;dx++) {
        const a=x+dx, b=y+dy, soil=world.getTileAt(a,b), plant=world.floraAt(a,b);
        const base=world.floorAt(a,b);
        if (Math.abs(a-cx)>radius || Math.abs(b-cy)>radius || !clearPlacementPath(world,cx,cy,a,b) ||
            world.featureAt(a,b) || world.hasTreeAt(a,b) || world.rubbleAt(a,b) || world.torchAt(a,b) ||
            (soil!==TileType.Grass && soil!==TileType.StoneShards) ||
            (kind==='wheat-sheaf' && (base || soil!==TileType.Grass)) ||
            (plant && plant!=='grass-1' && plant!=='berry-bush' && !(kind==='wheat-sheaf' && plant==='stubble')) ||
            (kind==='threshing-floor' && base!=='wood-floor' && base!=='wood-floor-v') ||
            (kind!=='threshing-floor' && players.some(p => Math.abs(p.x/size-a-.5)<=.8 && Math.abs(p.y/size-b-.5)<=.8))) {
          return {x,y,free:false};
        }
      }
      return {x,y,free:x!==cx || y!==cy};
    }
    if (floor && ['stook','straw-bale','threshing-floor','drying-rack'].includes(feature??'')) return {x,y,free:false};
    if (kind === 'roof-tile') {
      return {x, y, free: !isWall(feature) && !isDoor(feature) && !world.roofAt(x, y)};
    }
    const terrain = world.getTileAt(x, y);
    if (kind === 'wood-bridge' || kind === 'wood-bridge-v') {
      const span = bridgePlan(world, x, y, kind.endsWith('-v'));
      const free = span.length > 0 && span.every(p =>
        Math.abs(p.x-cx) <= radius && Math.abs(p.y-cy) <= radius &&
        clearPlacementPath(world,cx,cy,p.x,p.y) && !world.rubbleAt(p.x,p.y) && !world.roofAt(p.x,p.y));
      return {x, y, free, span: span.map(p => ({...p,
        frame: bridgeFrame(bridgeMask(world,p.x,p.y,span), world.featureAt(p.x,p.y) === 'bridge-post')}))};
    }
    if (kind === 'wood-post' && terrain === TileType.Water) {
      return {x, y, waterPost: true, free: (x !== cx || y !== cy) && !feature &&
        !world.floorAt(x,y) && !world.rubbleAt(x,y) && !world.roofAt(x,y)};
    }
    const flora = world.floraAt(x, y);
    if (kind === 'torch') {
      const mount = isWall(feature) || feature === 'wood-post';
      return { x, y, free: (!feature || (mount && cy > y)) && !world.torchAt(x,y)
        && !world.hasTreeAt(x,y) && !world.rubbleAt(x,y) && (!flora || flora === FloraKind.Grass1 || flora === FloraKind.BerryBush)
        && (terrain === TileType.Grass || terrain === TileType.StoneShards) };
    }
    const free = (floor || !world.torchAt?.(x,y)) && (floor || x !== cx || y !== cy)
      && (terrain === TileType.Grass || terrain === TileType.StoneShards)
      && !world.hasTreeAt(x, y) && !world.rubbleAt(x, y) && !(floor ? world.floorAt(x, y) : feature)
      && (!(door || isWall(kind)) || !world.roofAt(x, y))
      && (!door || supportsDoor(world.featureAt.bind(world), x, y, kind.endsWith('-v')))
      && (!flora || flora === FloraKind.Grass1 || flora === FloraKind.BerryBush)
      && (floor || !players.some(p => Math.abs(p.x / size - (x + 0.5)) <= 0.8 && Math.abs(p.y / size - (y + 0.5)) <= 0.8));
    return { x, y, free };
  });
}
