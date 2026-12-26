export type Direction = 'front' | 'back' | 'side';
export type Facing = { x: number; y: number };

export function direction(facing: Facing): Direction {
  return facing.x ? 'side' : facing.y < 0 ? 'back' : 'front';
}

/** Two steps per tile. The pose returns to neutral twice per stride. */
export function walkFrame(distance: number, size: number): number {
  return [0, 1, 0, 2][Math.floor(distance * 4 / size) % 4];
}
