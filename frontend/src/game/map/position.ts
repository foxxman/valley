export type Position = { x: number; y: number };

// v1 spawn is the centre of tile (8, 8). Only a new player gets this default.
export function initialPosition(value: Position | null): Position {
  if (value === null) return { x: 272, y: 272 };
  if (![value.x, value.y].every(n => Number.isFinite(n) && Math.abs(n) <= 1e7)) {
    throw new Error('Некорректная позиция игрока');
  }
  return value;
}

// A chest can appear on a saved position while its owner is offline.
export function freeCenter(position: Position, size: number, walkable: (x: number, y: number) => boolean) {
  const x = Math.floor(position.x / size);
  const y = Math.floor(position.y / size);
  for (let radius = 0; radius <= 64; radius++) {
    for (let dx = -radius; dx <= radius; dx++) {
      const dy = radius - Math.abs(dx);
      for (const ty of [y - dy, y + dy]) {
        if (walkable(x + dx, ty)) return { x: (x + dx + 0.5) * size, y: (ty + 0.5) * size };
      }
    }
  }
  return null;
}

// If a closing door covers our centre, return to the side we entered from.
// If it only clips our hitbox, stay on the current tile.
export function overlapCenter(position: Position, previous: Position | undefined, size: number,
  walkable: (x: number, y: number) => boolean) {
  const here = walkable(Math.floor(position.x / size), Math.floor(position.y / size));
  return freeCenter(here ? position : previous ?? position, size, walkable);
}
