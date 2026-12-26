/** Reserve depths 3…5 for the world, above shadows (2) and below UI (9+). */
export function actorDepth(y: number): number {
  return 4 + y / (Math.abs(y) + 1_000_000);
}

/** A tree is anchored at the foot of its trunk. */
export function coversActor(
  treeX: number, footY: number, width: number, height: number,
  actorX: number, actorY: number, size: number,
): boolean {
  return footY > actorY + size / 2
    && actorY + size / 3 > footY - height
    && Math.abs(treeX - actorX) < width / 2 + size / 4;
}
