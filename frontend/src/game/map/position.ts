export type Position = { x: number; y: number };

// v1 spawn is the centre of tile (8, 8). Only a new player gets this default.
export function initialPosition(value: Position | null): Position {
  if (value === null) return { x: 272, y: 272 };
  if (![value.x, value.y].every(n => Number.isFinite(n) && Math.abs(n) <= 1e7)) {
    throw new Error('Некорректная позиция игрока');
  }
  return value;
}
