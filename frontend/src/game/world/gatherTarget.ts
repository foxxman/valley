import { furnishingNames, isFurnishing, restSpot, isDoor, isWall } from './features';
import { wildBerries, FloraKind } from './flora';
import { NodeKind } from './nodes';
import { TileType } from './tiles';

const flowers: Record<string, FloraKind> = {
  [FloraKind.Flower0]: FloraKind.Flower0,
  [FloraKind.Flower1]: FloraKind.Flower1,
  [FloraKind.Flower2]: FloraKind.Flower2,
  [FloraKind.Flower3]: FloraKind.Flower3,
};

export type GatherTarget = {
  x: number;
  y: number;
  kind: FloraKind;
};

/** Под ногами, иначе ортогональный сосед по взгляду. Трава и кувшинки не цветы. */
export function gatherTarget(
  floraAt: (x: number, y: number) => FloraKind | null,
  tileX: number,
  tileY: number,
  facing: { x: number; y: number },
): GatherTarget | null {
  const under = flowers[floraAt(tileX, tileY) ?? ''];
  if (under) {
    return { x: tileX, y: tileY, kind: under };
  }
  const ahead = flowers[floraAt(tileX + facing.x, tileY + facing.y) ?? ''];
  if (ahead) {
    return { x: tileX + facing.x, y: tileY + facing.y, kind: ahead };
  }
  return null;
}

export const ActionKind = {
  Gather: 'gather',
  Strike: 'strike',
  Open: 'open',
  Door: 'door',
  Loot: 'loot',
  RemoveRoof: 'remove-roof',
} as const;

export type ActionKind = (typeof ActionKind)[keyof typeof ActionKind];

export type ActionTarget = {
  action: ActionKind;
  roofPlan?: string;
  x: number;
  y: number;
  kind: string;
};

export function buildingName(kind: string): string | null {
  if (isFurnishing(kind)) return furnishingNames[kind];
  if (kind === 'wood-bridge') return 'секцию моста';
  if (kind === 'bridge-post') return 'опору моста';
  if (kind === 'wood-post') return 'столб';
  if (isWall(kind)) return 'стену';
  if (isDoor(kind)) return 'дверь';
  if (kind === 'wood-floor' || kind === 'wood-floor-v') return 'пол';
  if (kind === 'chest') return 'сундук';
  if (kind === 'workbench') return 'верстак';
  return null;
}

// X targets only the exposed layer of the tile directly ahead.
export function dismantleTarget(x: number, y: number, feature: string | null, floor: string | null, rubble?: string | null): ActionTarget | null {
  if (rubble) return null;
  const kind = feature ?? floor;
  return kind && buildingName(kind) ? {action: ActionKind.Strike, x, y, kind} : null;
}

/** Дерево или сплошной камень по взгляду важнее цветка: на эти клетки встать нельзя. */
export function actionTarget(
  floraAt: (x: number, y: number) => FloraKind | null,
  hasTreeAt: (x: number, y: number) => boolean,
  tileAt: (x: number, y: number) => TileType,
  tileX: number,
  tileY: number,
  facing: { x: number; y: number },
  featureAt: (x: number, y: number) => string | null,
  rubbleAt?: (x: number, y: number) => string | null,
): ActionTarget | null {
  const aheadX = tileX + facing.x;
  const aheadY = tileY + facing.y;
  if (rubbleAt?.(aheadX, aheadY)) return { action: ActionKind.Loot, x: aheadX, y: aheadY, kind: 'rubble' };
  const feature = featureAt(aheadX, aheadY);
  if (feature && isDoor(feature)) {
    return { action: ActionKind.Door, x: aheadX, y: aheadY, kind: feature };
  }
  if (feature && (restSpot(feature) || feature === 'workbench' || feature === 'chest')) {
    return { action: ActionKind.Open, x: aheadX, y: aheadY, kind: feature };
  }
  if (rubbleAt?.(tileX, tileY)) return { action: ActionKind.Loot, x: tileX, y: tileY, kind: 'rubble' };
  if (hasTreeAt(aheadX, aheadY)) {
    return { action: ActionKind.Strike, x: aheadX, y: aheadY, kind: NodeKind.Tree };
  }
  if (tileAt(aheadX, aheadY) === TileType.Stone) {
    return { action: ActionKind.Strike, x: aheadX, y: aheadY, kind: NodeKind.Stone };
  }
  for(const [x,y] of [[tileX,tileY],[aheadX,aheadY]] as const){
    if(!featureAt(x,y)&&wildBerries(floraAt(x,y),x,y)) return {action:ActionKind.Gather,x,y,kind:'berries'};
  }
  const flower = gatherTarget(floraAt, tileX, tileY, facing);
  if (!flower) {
    return null;
  }
  return { action: ActionKind.Gather, x: flower.x, y: flower.y, kind: flower.kind };
}
