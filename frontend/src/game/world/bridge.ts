import type { ChunkWorld } from './chunkWorld';
import { TileType } from './tiles';

type Site = Pick<ChunkWorld, 'floorAt' | 'featureAt' | 'getTileAt'>;
type Point = { x: number; y: number };
const directions = [[0,-1], [1,0], [0,1], [-1,0]] as const;
export const bridgeFrame = (mask: number, post = false) => 'bridge/' + String(mask + (post ? 16 : 0)).padStart(2, '0');
export const bridgeFrames = Array.from({length: 33}, (_, i) => bridgeFrame(i));
export const isDeck = (world: Site, x: number, y: number) => world.floorAt(x, y) === 'wood-bridge';
export const openWater = (world: Site, x: number, y: number) =>
  world.getTileAt(x, y) === TileType.Water && !isDeck(world, x, y);

function contains(cells: Point[], x: number, y: number) {
  return cells.some(p => p.x === x && p.y === y);
}

// Each open edge leads to a bank or a deck. A bare pile is still in water.
export function bridgeMask(world: Site, x: number, y: number, preview: Point[] = []) {
  let mask = 0;
  directions.forEach(([dx,dy], i) => {
    if (!openWater(world, x+dx, y+dy) || contains(preview, x+dx, y+dy)) mask |= 1 << i;
  });
  return mask;
}

export function railBlocks(world: Site, x: number, y: number, nx: number, ny: number) {
  return (isDeck(world,x,y) && openWater(world,nx,ny)) ||
    (isDeck(world,nx,ny) && openWater(world,x,y));
}

// Mirrors mapstate.bridgeSite.plan. Buy the whole gap in one transaction.
export function bridgePlan(world: Site, x: number, y: number, vertical: boolean): Point[] {
  if (!openWater(world,x,y)) return [];
  const anchor = (a: number, b: number) =>
    world.getTileAt(a,b) !== TileType.Water || world.featureAt(a,b) === 'bridge-post';
  const cells = [{x,y}];
  if (!anchor(x,y)) {
    for (const sign of [-1,1]) {
      const dx = vertical ? 0 : sign, dy = vertical ? sign : 0;
      if (anchor(x+dx,y+dy)) continue;
      if (!anchor(x+2*dx,y+2*dy)) return [];
      if (!isDeck(world,x+dx,y+dy)) cells.push({x:x+dx,y:y+dy});
    }
    // No more than two intermediate cells, including existing decking.
    const dx = vertical ? 0 : 1, dy = vertical ? 1 : 0;
    if (!anchor(x-dx,y-dy) && !anchor(x+dx,y+dy)) return [];
  }
  const deck = (a: number,b: number) => isDeck(world,a,b) || contains(cells,a,b);
  for (const p of cells) {
    for (const dx of [-1,1]) for (const dy of [-1,1]) {
      if (deck(p.x+dx,p.y) && deck(p.x,p.y+dy) && deck(p.x+dx,p.y+dy)) return [];
    }
  }
  return cells;
}
