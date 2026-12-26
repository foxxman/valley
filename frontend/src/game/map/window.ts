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

// All subscribers receive every world revision, even outside their window.
// A batch is accepted once, regardless of whether HTTP or the socket wins.
type Batch = { revision: number; cells: MapCell[] };
type Pending = { center: Center; base: number; events: Batch[] };

export class JournalWindow {
  private pending?: Pending;
  private retryAt = 0;
  private stale = false;
  private current: Center;
  private closed = false;
  private highestSeen: number;

  constructor(
    spawn: Position,
    private readonly fetchCells: (center: Center) => Promise<MapResult<MapJournal>>,
    private readonly replace: (center: Center, cells: MapCell[]) => void,
    private revision = 0,
  ) {
    this.current = centerOf(spawn);
    this.highestSeen = revision;
  }

  reconnect(): void {
    this.stale = true;
    this.retryAt = 0;
  }

  close(): void {
    this.closed = true;
    this.pending = undefined;
  }

  acceptBatch(primary: MapCell, extra: MapCell[] = []): MapCell[] {
    if (this.closed) return [];
    const revision = primary.revision;
    if (revision === undefined || !Number.isSafeInteger(revision) || revision < 1) {
      this.reconnect();
      return [];
    }
    if (revision <= this.revision) return [];
    this.highestSeen = Math.max(this.highestSeen, revision);
    // Never apply part of a history with a hole. The next snapshot covers
    // all already committed changes, including out-of-order publications.
    if (revision !== this.revision + 1) return [];
    this.revision = revision;
    const cells = [primary, ...extra];
    const request = this.pending;
    if (request) {
      const visible = cells.filter(c => contains(request.center, c.x, c.y));
      if (visible.length) request.events.push({revision, cells: visible});
    }
    return cells.filter(c => contains(this.current, c.x, c.y));
  }

  update(position: Position, now: number): void {
    if (this.closed || this.pending || now < this.retryAt) return;
    const center = centerOf(position);
    if (!this.stale && this.revision >= this.highestSeen && distance(this.current, center) < 2) return;
    this.stale = false;
    const request: Pending = { center, base: this.revision, events: [] };
    this.pending = request;
    void this.fetchCells(center).then(result => {
      if (this.closed) return;
      this.pending = undefined;
      if (!result.ok || !Number.isSafeInteger(result.data.revision) || result.data.revision < request.base) {
        this.stale = true;
        this.retryAt = now + 2000;
        return;
      }
      const { revision, cells } = result.data;
      const newer = request.events.filter(batch => batch.revision > revision);
      this.current = center;
      this.revision = Math.max(this.revision, revision);
      this.replace(center, cells.concat(newer.flatMap(batch => batch.cells)));
    });
  }
}
