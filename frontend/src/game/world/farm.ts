import type { ChunkTerrain } from './generate-chunk';
import { ActionKind, type ActionTarget } from './gatherTarget';

// Mirrors worldgen.Meadow. Keep a tile between patches across chunk boundaries.
export function addWildWheat(c: ChunkTerrain, seed: number, cx: number, cy: number) {
  const h = (seed ^ Math.imul(cx, 73856093) ^ Math.imul(cy, 19349663)) >>> 0;
  if ((!cx && !cy) || h % 3 === 0) return;
  const free = (i: number) => c.tiles[i] === 'grass' && !c.trees[i] && !c.flora[i];
  for (let j = 0; j < 169; j++) {
    const n = (h % 169 + j * 37) % 169;
    const x = 1 + n % 13, y = 1 + Math.floor(n / 13), i = y * 16 + x;
    if (!free(i)) continue;
    let near = h % 11 === 0;
    for (let dy = -3; dy <= 3 && !near; dy++) {
      for (let dx = -3; dx <= 3; dx++) {
        if (x+dx >= 0 && x+dx < 16 && y+dy >= 0 && y+dy < 16 && c.tiles[i+dy*16+dx] === 'water') {
          near = true;
          break;
        }
      }
    }
    if (!near) continue;
    [0, 1, 16, 17].forEach((d,k) => {
      if (k <= h % 4 && free(i+d)) c.flora[i+d] = 'wild-wheat';
    });
    return;
  }
}

export const farmHints: Record<string, string> = {
  'wild-wheat': 'E — собрать дикое зерно',
  till: 'E — вспахать землю',
  sow: 'E — посеять зерно из рюкзака',
  reap: 'E — сжать пшеницу',
  'clear-stubble': 'E — убрать стерню',
  restore: 'E — вернуть траву',
  uproot: 'Удерживайте X — уничтожить посев',
};

export function farmTarget(x: number, y: number, flora: string | null, hand: string): ActionTarget | null {
  const action = ActionKind.Gather;
  const hoe = hand === 'wood-hoe' || hand === 'stone-hoe';
  if (flora === 'wild-wheat') return {action,x,y,kind:flora};
  if (flora === 'wheat-ripe') return {action,x,y,kind:'reap'};
  if (flora === 'tilled') return {action,x,y,kind:hand === 'stone-shovel' ? 'restore' : 'sow'};
  if (!hoe) return null;
  if (!flora) return {action,x,y,kind:'till'};
  if (flora === 'stubble') return {action,x,y,kind:'clear-stubble'};
  if (['wheat-sown','wheat-sprout','wheat-heading'].includes(flora)) return {action,x,y,kind:'uproot'};
  return null;
}
