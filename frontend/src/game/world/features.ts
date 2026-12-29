export const furnishingNames: Record<string,string> = {
  'straw-mat': 'подстилку',
  'sleeping-bag': 'спальный мешок',
  'campfire': 'костёр',
  'chair': 'стул',
  'bed': 'кровать',
  'soft-bed': 'мягкую кровать',
  'royal-bed': 'резную кровать',
  'window': 'стену с окном',
  'stove': 'печь',
  'table': 'стол',
  'wardrobe': 'шкаф',
  'rug': 'ковёр',
  'nightstand': 'тумбочку',
  'planter': 'горшок с цветами',
  'painting': 'картину',
};

export function isFurnishing(kind?: string | null) {
  return !!kind && Object.prototype.hasOwnProperty.call(furnishingNames,kind);
}

export function restSpot(kind?: string | null) {
  return !!kind && ['straw-mat', 'sleeping-bag', 'campfire', 'chair', 'bed', 'soft-bed', 'royal-bed'].includes(kind);
}

export function isPlaceable(kind: string | null | undefined) {
  return ['wheat-sheaf','drying-rack','threshing-floor','straw-bale'].includes(kind ?? '') || isFurnishing(kind) || kind === 'torch' || kind === 'wood-bridge' || kind === 'chest' || kind === 'workbench' || kind === 'wood-post' || kind === 'roof-tile' || isBuildingItem(kind);
}

export function isBuildingItem(kind: string | null | undefined) {
  return kind === 'wood-wall' || kind === 'wood-door' || kind === 'wood-floor';
}

export function isWall(kind: string | null | undefined) {
  return kind === 'window' || kind === 'wood-wall' || kind === 'wood-wall-v';
}

export function isDoor(kind: string | null | undefined) {
  return kind === 'wood-door' || kind === 'wood-door-v' ||
    kind === 'wood-door-open' || kind === 'wood-door-v-open';
}

export function blocksMovement(kind: string | null | undefined) {
  return kind === 'stook' || kind === 'drying-rack' || kind === 'straw-bale' || (isFurnishing(kind) && kind !== 'rug') || kind === 'wood-post' || isWall(kind) || kind === 'wood-door' || kind === 'wood-door-v' ||
    kind === 'chest' || kind === 'workbench';
}

type ReadCell = (x: number, y: number) => string | null;

export function supportsDoor(read: ReadCell, x: number, y: number, vertical: boolean) {
  const dx = vertical ? 0 : 1;
  const dy = vertical ? 1 : 0;
  return isWall(read(x - dx, y - dy)) && isWall(read(x + dx, y + dy));
}

export function wallMask(read: ReadCell, x: number, y: number) {
  const connects = (value: string | null, vertical: boolean) =>
    isWall(value) || (value && isDoor(value) && value.includes('-v') === vertical);
  return (connects(read(x, y - 1), true) ? 1 : 0) |
    (connects(read(x + 1, y), false) ? 2 : 0) |
    (connects(read(x, y + 1), true) ? 4 : 0) |
    (connects(read(x - 1, y), false) ? 8 : 0);
}

export function buildingFrame(kind: string, mask = 0, variant = 0) {
  const axis = kind.includes('-v') ? 'v' : 'h';
  if (isDoor(kind)) return 'door/' + axis + (kind.endsWith('-open') ? '_open' : '_closed');
  if (isWall(kind)) return mask === 0 && axis === 'v' ? 'wall/00v' : 'wall/' + String(mask).padStart(2, '0');
  return 'floor/' + axis + (variant % 4);
}
