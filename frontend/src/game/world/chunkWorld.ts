import { readBatch } from './yard';
import { addWildWheat } from './farm';
import { blocksMovement, isDoor, isWall } from './features';
import { contains, type Center } from '../map/window';
import { supportsGenerator } from './version';
import type { MapCell, MapLayers } from '../map/types';
import { generateChunkTerrain } from './generate-chunk';
import { FloraKind } from './flora';
import { NodeKind, nodeDurability } from './nodes';
import { TileType, TILE_WALKABLE } from './tiles';

export const DEFAULT_CHUNK_SIZE = 16;

export type ChunkData = {
  cx: number;
  cy: number;
  tiles: TileType[];
  /** Overlay layer; true = small tree on that cell (only on grass). */
  trees: boolean[];
  /** Walkable flower/grass overlays. */
  flora: Array<FloraKind | null>;
  /** Placed features, independent of terrain and shores. */
  features: Array<string | null>;
};

/** Serializable world state — ready for future save/load. */
export type WorldSnapshot = {
  seed: number;
  generatorVersion?: number;
  chunkSize: number;
  chunks: ReadonlyArray<{
    cx: number;
    cy: number;
    tiles: TileType[];
    trees: boolean[];
    flora: Array<FloraKind | null>;
  }>;
};

const tileByName: Record<string, TileType> = {
  [TileType.Grass]: TileType.Grass,
  [TileType.Water]: TileType.Water,
  [TileType.Stone]: TileType.Stone,
  [TileType.StoneShards]: TileType.StoneShards,
};

const floraByName = new Map<string, FloraKind>(Object.values(FloraKind).map(value => [value, value]));

function chunkKey(cx: number, cy: number): string {
  return `${cx},${cy}`;
}

function floorDiv(value: number, size: number): number {
  return Math.floor(value / size);
}

function mod(value: number, size: number): number {
  return ((value % size) + size) % size;
}

function remainingDurability(value: string | null | undefined): number | null {
  if (typeof value !== 'string' || !/^[0-9]+$/.test(value)) {
    return null;
  }
  const parsed = Number(value);
  if (!Number.isInteger(parsed) || parsed < 1) {
    return null;
  }
  return parsed;
}

function blankFeatures(size: number): Array<string | null> {
  return Array.from({ length: size * size }, () => null);
}

/**
 * Infinite chunked world. Chunks generate on first access.
 * `releaseFarChunks` drops generated chunks outside the player's neighborhood;
 * the same seed rebuilds them. Journal overrides stay and are painted after
 * generation. Chunks loaded via `fromSnapshot` stay pinned, because a save
 * may differ from regeneration.
 */
export class ChunkWorld {
  readonly seed: number;
  readonly chunkSize: number;

  private readonly chunks = new Map<string, ChunkData>();
  /** Snapshot chunks. Not released, so a loaded save is not overwritten by generation. */
  private readonly pinnedChunks = new Set<string>();
  /** Sparse journal. Survives `releaseFarChunks`. */
  private readonly overrides = new Map<string, MapLayers>();

  private bounds?: { left: number; top: number; right: number; bottom: number };

  constructor(seed: number, chunkSize: number = DEFAULT_CHUNK_SIZE, readonly generatorVersion = 1) {
    if (!supportsGenerator(generatorVersion)) throw new Error('Unsupported world generator');
    this.seed = seed;
    this.chunkSize = chunkSize;
  }

  static fromSnapshot(snapshot: WorldSnapshot): ChunkWorld {
    const world = new ChunkWorld(snapshot.seed, snapshot.chunkSize, snapshot.generatorVersion);
    for (const chunk of snapshot.chunks) {
      const key = chunkKey(chunk.cx, chunk.cy);
      world.pinnedChunks.add(key);
      world.chunks.set(key, {
        cx: chunk.cx,
        cy: chunk.cy,
        tiles: chunk.tiles.slice(),
        trees: chunk.trees.slice(),
        flora: chunk.flora.slice(),
        features: blankFeatures(snapshot.chunkSize),
      });
    }
    return world;
  }

  toSnapshot(): WorldSnapshot {
    return {
      seed: this.seed,
      generatorVersion: this.generatorVersion,
      chunkSize: this.chunkSize,
      chunks: [...this.chunks.values()].map((chunk) => ({
        cx: chunk.cx,
        cy: chunk.cy,
        tiles: chunk.tiles.slice(),
        trees: chunk.trees.slice(),
        flora: chunk.flora.slice(),
      })),
    };
  }

  /** Remember the journal, then paint any chunks that are already generated. */
  loadCells(cells: readonly MapCell[]): void {
    for (const cell of cells) {
      this.applyCell(cell);
    }
  }

  /** Evict the previous window and invalidate only chunks whose visible layers changed. */
  replaceWindow(center: Center, cells: MapCell[]): Center[] {
    const next = new Map<string, MapLayers>();
    for (const { x, y, layers } of cells) {
      if (!contains(center, x, y)) continue;
      const key = `${x},${y}`;
      next.set(key, { ...next.get(key), ...layers });
    }
    const dirty = new Map<string, Center>();
    for (const key of new Set([...next.keys(), ...this.overrides.keys()])) {
      const before = this.overrides.get(key);
      const after = next.get(key);
      if (['tree', 'terrain', 'flora', 'feature', 'floor', 'rubble', 'batch'].every(k => before?.[k] === after?.[k])) continue;
      const [x, y] = key.split(',').map(Number);
      for (const { cx, cy } of this.affectedChunks(x!, y!)) {
        const id = chunkKey(cx, cy);
        if (this.chunks.delete(id)) dirty.set(id, { cx, cy });
      }
    }
    this.bounds = undefined;
    this.overrides.clear();
    for (const [key, layers] of next) this.overrides.set(key, layers);
    return [...dirty.values()];
  }

  // Wall connections and floor edges can straddle a chunk boundary.
  affectedChunks(x: number, y: number): Center[] {
    const result = new Map<string, Center>();
    for (const [dx, dy] of [[0,0], [0,-1], [1,0], [0,1], [-1,0]] as const) {
      const {cx, cy} = this.worldToChunk(x + dx, y + dy);
      result.set(chunkKey(cx, cy), {cx, cy});
    }
    return [...result.values()];
  }

  /** Merge one cell. Applying the same patch twice leaves the same layers. */
  applyCell(cell: MapCell): void {
    const key = `${cell.x},${cell.y}`;
    const stored = { ...(this.overrides.get(key) ?? {}) };
    for (const [name, value] of Object.entries(cell.layers)) {
      if (typeof value === 'string' || value === null) {
        stored[name] = value;
      }
    }
    if ('feature' in cell.layers) this.bounds = undefined;
    this.overrides.set(key, stored);

    const located = this.worldToChunk(cell.x, cell.y);
    const chunk = this.chunks.get(chunkKey(located.cx, located.cy));
    if (!chunk) {
      return;
    }
    this.paint(chunk, located.lx, located.ly, cell.layers);
  }

  /**
   * Cells whose durability layer holds a positive remainder.
   * A cleared tree hides the bar even if a stale number is still stored.
   */
  damagedCells(): Array<{ x: number; y: number; remaining: number; max: number }> {
    const found: Array<{ x: number; y: number; remaining: number; max: number }> = [];
    for (const [key, layers] of this.overrides) {
      const exposedFloor = !layers.feature && layers.floor;
      if (layers.tree === null && !layers.feature && !exposedFloor) continue;
      const remaining = remainingDurability(exposedFloor ? layers.floor_durability : layers.durability);
      if (remaining === null) {
        continue;
      }
      const [xText, yText] = key.split(',');
      const x = Number(xText);
      const y = Number(yText);
      found.push({ x, y, remaining, max: this.breakableMax(x, y) });
    }
    return found;
  }

  /** Полная прочность клетки: камень дольше дерева. Осколки сюда не входят. */
  private breakableMax(tileX: number, tileY: number): number {
    if (this.featureAt(tileX, tileY) || this.floorAt(tileX, tileY)) return nodeDurability[NodeKind.Building];
    if (this.hasTreeAt(tileX, tileY)) {
      return nodeDurability[NodeKind.Tree];
    }
    if (this.getTileAt(tileX, tileY) === TileType.Stone) {
      return nodeDurability[NodeKind.Stone];
    }
    return nodeDurability[NodeKind.Tree];
  }

  /**
   * Feature and flora on a generated chunk. Does not create chunks: the tiles next to the
   * player are already loaded, and a distant read must not force generation.
   */
  batchAt(x:number,y:number) {
    return readBatch(this.overrides.get(x+','+y)?.batch);
  }

  featureAt(tileX: number, tileY: number): string | null {
    return this.overrides.get(`${tileX},${tileY}`)?.feature ?? null;
  }

  floorAt(tileX: number, tileY: number): string | null {
    return this.overrides.get(`${tileX},${tileY}`)?.floor ?? null;
  }

  roofAt(tileX: number, tileY: number): string | null {
    return this.overrides.get(`${tileX},${tileY}`)?.roof ?? null;
  }

  torchAt(x: number, y: number): boolean {
    return this.overrides.get(`${x},${y}`)?.torch === 'torch';
  }

  rubbleAt(tileX: number, tileY: number): string | null {
    return this.overrides.get(`${tileX},${tileY}`)?.rubble ?? null;
  }

  /** Roof sprites have their own layer. Never generate terrain to find them. */
  *roofCells(): IterableIterator<{ x: number; y: number }> {
    for (const [key, cell] of this.overrides) {
      if (!cell.roof) continue;
      const [x, y] = key.split(',').map(Number);
      yield { x, y };
    }
  }

  /** Outside this box an interior flood cannot be enclosed by known walls. */
  wallBounds() {
    if (this.bounds) return this.bounds;
    const box = { left: Infinity, top: Infinity, right: -Infinity, bottom: -Infinity };
    for (const [key, cell] of this.overrides) {
      if (!isWall(cell.feature) && !isDoor(cell.feature)) continue;
      const [x, y] = key.split(',').map(Number);
      box.left = Math.min(box.left, x);
      box.right = Math.max(box.right, x);
      box.top = Math.min(box.top, y);
      box.bottom = Math.max(box.bottom, y);
    }
    this.bounds = box;
    return box;
  }

  floraAt(tileX: number, tileY: number): FloraKind | null {
    const { cx, cy, lx, ly } = this.worldToChunk(tileX, tileY);
    const chunk = this.chunks.get(chunkKey(cx, cy));
    if (!chunk) {
      return null;
    }
    return chunk.flora[ly * this.chunkSize + lx] ?? null;
  }

  hasChunk(cx: number, cy: number): boolean {
    return this.chunks.has(chunkKey(cx, cy));
  }

  listChunkCoords(): Array<{ cx: number; cy: number }> {
    return [...this.chunks.values()].map((c) => ({ cx: c.cx, cy: c.cy }));
  }

  /** Create chunk if missing; returns whether it was newly generated. */
  ensureChunk(cx: number, cy: number): { chunk: ChunkData; created: boolean } {
    const key = chunkKey(cx, cy);
    const existing = this.chunks.get(key);
    if (existing) {
      return { chunk: existing, created: false };
    }

    const terrain = generateChunkTerrain(this.seed, cx, cy, this.chunkSize, this.generatorVersion);
    if (this.chunkSize === 16) addWildWheat(terrain, this.seed, cx, cy);
    const chunk: ChunkData = {
      cx,
      cy,
      tiles: terrain.tiles,
      trees: terrain.trees,
      flora: terrain.flora,
      features: blankFeatures(this.chunkSize),
    };
    this.applyStored(chunk);
    this.chunks.set(key, chunk);
    return { chunk, created: true };
  }

  worldToChunk(tileX: number, tileY: number): { cx: number; cy: number; lx: number; ly: number } {
    const cx = floorDiv(tileX, this.chunkSize);
    const cy = floorDiv(tileY, this.chunkSize);
    return {
      cx,
      cy,
      lx: mod(tileX, this.chunkSize),
      ly: mod(tileY, this.chunkSize),
    };
  }

  /**
   * Tile at world coordinates. Generates the owning chunk on demand.
   * Always returns grass|water (infinite world — never null).
   */
  getTileAt(tileX: number, tileY: number): TileType {
    const { cx, cy, lx, ly } = this.worldToChunk(tileX, tileY);
    const { chunk } = this.ensureChunk(cx, cy);
    return chunk.tiles[ly * this.chunkSize + lx] ?? TileType.Grass;
  }

  /** Whether a small tree occupies this cell. Generates chunk on demand. */
  hasTreeAt(tileX: number, tileY: number): boolean {
    const { cx, cy, lx, ly } = this.worldToChunk(tileX, tileY);
    const { chunk } = this.ensureChunk(cx, cy);
    return chunk.trees[ly * this.chunkSize + lx] ?? false;
  }

  /** Trees and placed objects block otherwise walkable terrain. */
  isWalkableAt(tileX: number, tileY: number): boolean {
    if (!TILE_WALKABLE[this.getTileAt(tileX, tileY)]) {
      return false;
    }
    return !this.hasTreeAt(tileX, tileY) && !blocksMovement(this.featureAt(tileX, tileY));
  }

  ensureChunksAround(tileX: number, tileY: number, radiusChunks: number): Array<{ cx: number; cy: number; created: boolean }> {
    const { cx, cy } = this.worldToChunk(tileX, tileY);
    const result: Array<{ cx: number; cy: number; created: boolean }> = [];

    for (let dy = -radiusChunks; dy <= radiusChunks; dy += 1) {
      for (let dx = -radiusChunks; dx <= radiusChunks; dx += 1) {
        const ncx = cx + dx;
        const ncy = cy + dy;
        const { created } = this.ensureChunk(ncx, ncy);
        result.push({ cx: ncx, cy: ncy, created });
      }
    }

    return result;
  }

  /**
   * Forget generated chunks outside the Chebyshev radius around the tile.
   * Pinned snapshot chunks and journal overrides are kept.
   */
  releaseFarChunks(tileX: number, tileY: number, keepRadiusChunks: number): void {
    const { cx, cy } = this.worldToChunk(tileX, tileY);
    const stale: string[] = [];

    for (const [key, chunk] of this.chunks) {
      if (this.pinnedChunks.has(key)) {
        continue;
      }
      if (
        Math.abs(chunk.cx - cx) > keepRadiusChunks ||
        Math.abs(chunk.cy - cy) > keepRadiusChunks
      ) {
        stale.push(key);
      }
    }

    for (const key of stale) {
      this.chunks.delete(key);
    }
  }

  private applyStored(chunk: ChunkData): void {
    const originX = chunk.cx * this.chunkSize;
    const originY = chunk.cy * this.chunkSize;
    for (let ly = 0; ly < this.chunkSize; ly += 1) {
      for (let lx = 0; lx < this.chunkSize; lx += 1) {
        const layers = this.overrides.get(`${originX + lx},${originY + ly}`);
        if (!layers) {
          continue;
        }
        this.paint(chunk, lx, ly, layers);
      }
    }
  }

  private paint(chunk: ChunkData, lx: number, ly: number, layers: MapLayers): void {
    const index = ly * this.chunkSize + lx;
    const painters: Record<string, (value: string | null) => void> = {
      terrain: (value) => {
        if (value === null) {
          return;
        }
        const tile = tileByName[value];
        if (tile) {
          chunk.tiles[index] = tile;
        }
      },
      tree: (value) => {
        if (value === null) {
          chunk.trees[index] = false;
          return;
        }
        if (value === 'present') {
          chunk.trees[index] = true;
        }
      },
      flora: (value) => {
        if (value === null) {
          chunk.flora[index] = null;
          return;
        }
        const kind = floraByName.get(value);
        if (kind) {
          chunk.flora[index] = kind;
        }
      },
      feature: (value) => {
        chunk.features[index] = value;
      },
    };
    for (const [name, value] of Object.entries(layers)) {
      if (typeof value !== 'string' && value !== null) {
        continue;
      }
      painters[name]?.(value);
    }
  }
}
