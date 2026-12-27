type Cell = {x: number; y: number};

// Canonical offsets shared by roof and bridge transactions with mapstate.footprint.
export function footprint(origin: Cell, cells: readonly Cell[]): string {
  return [...cells].sort((a, b) => a.x - b.x || a.y - b.y)
    .map(({x, y}) => [x - origin.x, y - origin.y].join(',')).join(';');
}
