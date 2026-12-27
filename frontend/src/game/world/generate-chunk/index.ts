import { placeRocks } from './rocks';
import { supportsGenerator } from '../version';
import { fillWater } from './water';
import { POND_CHANCE, RIDGE_CHANCE } from '../../../const/chunk';
import { createRng, mixSeed } from '../../../utils/rng';
import { TileType } from '../tiles';
import type { FloraKind } from '../flora';
import { placeDecor } from './decor';
import { tryPlacePond } from './pond';
import { clearSpawnPad } from './spawn';
import { tryPlaceStoneRidge } from './stoneRidge';
import type { ChunkTerrain } from './types';

export type { ChunkTerrain } from './types';

/**
 * Вода v1 локальна, v2 использует мировые координаты. Затем камни и декор.
 * Зона спавна остаётся чистой.
 */
export function generateChunkTerrain(
  worldSeed: number,
  chunkX: number,
  chunkY: number,
  chunkSize: number,
  version = 1,
): ChunkTerrain {
  if (!supportsGenerator(version) || (version === 3 && chunkSize !== 16)) throw new Error('Unsupported generator or chunk size');
  const cellCount = chunkSize * chunkSize;
  const tiles: TileType[] = new Array(cellCount).fill(TileType.Grass);
  const trees: boolean[] = new Array(cellCount).fill(false);
  const flora: Array<FloraKind | null> = new Array(cellCount).fill(null);
  const rng = createRng(mixSeed(worldSeed, chunkX, chunkY));

  const isOrigin = chunkX === 0 && chunkY === 0;
  const spawnCx = Math.floor(chunkSize / 2);
  const spawnCy = Math.floor(chunkSize / 2);

  let interior: Uint8Array | undefined;
  if (version >= 2) {
    interior = fillWater(tiles, worldSeed, chunkX * chunkSize, chunkY * chunkSize, chunkSize);
  } else if (rng() < POND_CHANCE) {
    tryPlacePond(tiles, chunkSize, rng, isOrigin, spawnCx, spawnCy);
  }

  if (version === 3) {
    placeRocks(tiles, worldSeed, chunkX, chunkY, chunkSize);
  } else if (rng() < RIDGE_CHANCE) {
    tryPlaceStoneRidge(tiles, chunkSize, rng, isOrigin, spawnCx, spawnCy);
  }

  if (isOrigin) {
    clearSpawnPad(tiles, chunkSize, spawnCx, spawnCy);
  }

  placeDecor(tiles, trees, flora, chunkSize, rng, isOrigin, spawnCx, spawnCy, interior);

  return { tiles, trees, flora };
}
