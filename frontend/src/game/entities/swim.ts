import type Phaser from 'phaser';
import { AssetKey } from '../assets';
import type { ChunkWorld } from '../world/chunkWorld';
import { resolveTerrainVisual } from '../world/terrainVisual';
import { openWater } from '../world/bridge';

/** На воде скорость в 2 раза ниже. */
export const SWIM_SPEED_FACTOR = 0.5;
/** Доля видимой высоты спрайта при плавании (низ обрезается на 20%). */
export const SWIM_VISIBLE_RATIO = 0.8;

/** Визуалы воды, где фигурка обрезается снизу (не прямой берег). */
const SWIM_CLIP_VISUALS: ReadonlySet<AssetKey> = new Set([
  AssetKey.ShoreChannel,
  AssetKey.ShoreEnd,
  AssetKey.ShorePool,
  AssetKey.WaterRipple,
  AssetKey.Water,
  AssetKey.ShoreCorner,
  AssetKey.ShoreCornerInner,
]);

export type SwimState = {
  inWater: boolean;
  clipBottom: boolean;
};

export function swimStateAt(
  world: ChunkWorld,
  x: number,
  y: number,
  tileSize: number,
): SwimState {
  const tileX = Math.floor(x / tileSize);
  const tileY = Math.floor(y / tileSize);
  if (!openWater(world, tileX, tileY)) {
    return { inWater: false, clipBottom: false };
  }

  const visual = resolveTerrainVisual(world, tileX, tileY);
  return {
    inWater: true,
    clipBottom: SWIM_CLIP_VISUALS.has(visual.key),
  };
}

/**
 * Прячет низ спрайта под водой.
 * Якорь остаётся в центре полной фигурки, поэтому голова не смещается.
 */
export function applySwimCrop(
  sprite: Phaser.GameObjects.Image,
  baseSize: number,
  clipBottom: boolean,
): void {
  sprite.setDisplaySize(baseSize, baseSize);
  if (clipBottom) {
    // Equipped poses include transparent padding around the same 16px body.
    const top = (sprite.frame.height - 16) / 2;
    sprite.setCrop(0, 0, sprite.frame.width, top + Math.round(16 * SWIM_VISIBLE_RATIO));
  } else {
    sprite.setCrop();
  }
}
