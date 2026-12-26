import type { MapCell, MapJournal, MapResult } from './types';
import type { Position } from './position';

export type Center = { cx: number; cy: number };
const RADIUS = 5;
const size = 16;
const distance = (a: Center, b: Center) => Math.max(Math.abs(a.cx - b.cx), Math.abs(a.cy - b.cy));
export function centerOf(p: Position): Center {
  return { cx: Math.floor(p.x / (size * 32)), cy: Math.floor(p.y / (size * 32)) };
}
export function contains(c: Center, x: number, y: number): boolean {
  return distance(c, { cx: Math.floor(x / size), cy: Math.floor(y / size) }) <= RADIUS;
}

// Events that race a snapshot must win over its older layer values.
export class JournalWindow {
  private pending?: { center: Center; events: MapCell[] };
  private retryAt = 0;
  private stale = false;
  private current: Center;
  private closed = false;
  constructor(
    spawn: Position,
    private readonly fetchCells: (center: Center) => Promise<MapResult<MapJournal>>,
    private readonly replace: (center: Center, cells: MapCell[]) => void,
  ) {
    this.current = centerOf(spawn);
  }

  reconnect(): void {
    this.stale = true;
    this.retryAt = 0;
  }

  close(): void {
    this.closed = true;
    this.pending = undefined;
  }

  accept(cell: MapCell): boolean {
    const request = this.pending;
    if (request && contains(request.center, cell.x, cell.y)) request.events.push(cell);
    return contains(this.current, cell.x, cell.y);
  }

  update(position: Position, now: number): void {
    if (this.closed || this.pending || now < this.retryAt) return;
    const center = centerOf(position);
    if (!this.stale && distance(this.current, center) < 2) return;
    this.stale = false;
    const request = { center, events: [] as MapCell[] };
    this.pending = request;
    void this.fetchCells(center).then(result => {
      if (this.closed) return;
      this.pending = undefined;
      if (!result.ok) {
        this.stale = true;
        this.retryAt = now + 2000;
        return;
      }
      this.current = center;
      this.replace(center, result.data.cells.concat(request.events));
    });
  }
}
