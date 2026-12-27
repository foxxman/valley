import { AssetKey } from '../assets';
import type { ChunkWorld } from './chunkWorld';
import { isLandTile, TileType } from './tiles';

/** Биты соседей по сторонам света. */
const Bit = {
  N: 1,
  E: 2,
  S: 4,
  W: 8,
} as const;

/** Биты диагональных соседей. */
const Diag = {
  NE: 1,
  SE: 2,
  SW: 4,
  NW: 8,
} as const;

export type TerrainVisual = {
  key: AssetKey;
  angle: number;
  extraTips?: number[];
};

type NeighborMask = {
  cardinal: number;
  diagonal: number;
};

/**
 * Соседи-суша вокруг клетки воды.
 * Берег всегда на клетке Water, граничащей с сушей.
 */
function landNeighborsAt(world: ChunkWorld, x: number, y: number): NeighborMask {
  let cardinal = 0;
  let diagonal = 0;

  if (isLandTile(world.getTileAt(x, y - 1))) cardinal |= Bit.N;
  if (isLandTile(world.getTileAt(x + 1, y))) cardinal |= Bit.E;
  if (isLandTile(world.getTileAt(x, y + 1))) cardinal |= Bit.S;
  if (isLandTile(world.getTileAt(x - 1, y))) cardinal |= Bit.W;

  if (isLandTile(world.getTileAt(x + 1, y - 1))) diagonal |= Diag.NE;
  if (isLandTile(world.getTileAt(x + 1, y + 1))) diagonal |= Diag.SE;
  if (isLandTile(world.getTileAt(x - 1, y + 1))) diagonal |= Diag.SW;
  if (isLandTile(world.getTileAt(x - 1, y - 1))) diagonal |= Diag.NW;

  return { cardinal, diagonal };
}

const sides = [Bit.N, Bit.E, Bit.S, Bit.W];
const corners = [Bit.N | Bit.W, Bit.N | Bit.E, Bit.S | Bit.E, Bit.S | Bit.W];
const diagonals = [Diag.NW, Diag.NE, Diag.SE, Diag.SW];

/** Each diagonal needs its own tip unless an adjacent edge already covers it. */
function waterShoreVisual({ cardinal, diagonal }: NeighborMask): TerrainVisual {
  const tips: number[] = [];
  for (let i = 0; i < 4; i++) {
    if ((diagonal & diagonals[i]) && !(cardinal & corners[i])) tips.push(i * 90);
  }

  if (cardinal === 15) return { key: AssetKey.ShorePool, angle: 0 };
  if (cardinal === (Bit.W | Bit.E)) return { key: AssetKey.ShoreChannel, angle: 0 };
  if (cardinal === (Bit.N | Bit.S)) return { key: AssetKey.ShoreChannel, angle: 90 };
  const opening = [Bit.S, Bit.W, Bit.N, Bit.E].findIndex((bit) => cardinal === (15 ^ bit));
  if (opening !== -1) return { key: AssetKey.ShoreEnd, angle: opening * 90 };

  const corner = corners.findIndex((pair) => (cardinal & pair) === pair);
  if (corner !== -1) {
    return { key: AssetKey.ShoreCorner, angle: corner * 90, extraTips: tips };
  }
  const side = sides.findIndex((bit) => cardinal & bit);
  if (side !== -1) {
    return { key: AssetKey.ShoreStraight, angle: side * 90, extraTips: tips };
  }
  if (tips.length) {
    return { key: AssetKey.ShoreCornerInner, angle: tips[0], extraTips: tips.slice(1) };
  }
  return { key: AssetKey.Water, angle: 0 };
}

const SOLID_VISUAL: Partial<Record<TileType, TerrainVisual>> = {
  [TileType.Grass]: { key: AssetKey.Grass, angle: 0 },
  [TileType.Stone]: { key: AssetKey.Stone, angle: 0 },
  [TileType.StoneShards]: { key: AssetKey.StoneShards, angle: 0 },
};

export function resolveTerrainVisual(world: ChunkWorld, x: number, y: number): TerrainVisual {
  const tile = world.getTileAt(x, y);
  const solid = SOLID_VISUAL[tile];
  if (solid) {
    return solid;
  }
  return waterShoreVisual(landNeighborsAt(world, x, y));
}
