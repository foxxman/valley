import type Phaser from 'phaser';
import type { ChunkWorld } from '../world/chunkWorld';
import { visibleChunks } from '../visual/viewport';
import { cellKey, roofConfirmation, type Cell } from './plan';
import { roofFrame } from './tiles';
import { currentRoom, exteriorEntrances, revealedRoom, roofSurface, type Entrance } from './visibility';

const depth = 15; // above names and damage bars, below HUD

export class RoofLayer {
  private readonly tiles = new Map<string, Phaser.GameObjects.Image>();
  private readonly eaves: Phaser.GameObjects.Graphics;
  private entrances: Entrance[] = [];
  private confirmation?: { key: string; plan: string };
  private revealed = new Set<string>();
  private surface = new Map<string, Cell>();
  private dirty = true;
  private viewport = '';

  constructor(
    private readonly scene: Phaser.Scene,
    private readonly world: ChunkWorld,
    private readonly size: number,
  ) {
    this.eaves = scene.add.graphics().setDepth(depth + 1);
  }

  invalidate(): void {
    this.dirty = true;
  }

  tilesAbove(x: number, y: number): number {
    return this.revealed.has(cellKey(x, y)) ? this.revealed.size : 0;
  }

  confirmationAt(x: number, y: number): string | undefined {
    const key = cellKey(x, y);
    if (!this.revealed.has(key)) return;
    if (this.confirmation?.key !== key) {
      const cells = Array.from(this.revealed, coordinate => {
        const [x, y] = coordinate.split(',').map(Number);
        return {x, y};
      });
      this.confirmation = {key, plan: roofConfirmation({x, y}, cells)};
    }
    return this.confirmation.plan;
  }

  hiddenAt(x: number, y: number): boolean {
    return !!this.world.roofAt(x, y) && !this.revealed.has(cellKey(x, y));
  }

  update(pixelX: number, pixelY: number): void {
    const focus = currentRoom(this.world, pixelX, pixelY, this.size);
    const changed = focus ? !this.revealed.has(cellKey(focus.x, focus.y)) : this.revealed.size > 0;
    if (this.dirty || changed) {
      this.dirty = false;
      this.confirmation = undefined;
      this.revealed = revealedRoom(this.world, focus);
      this.surface = roofSurface(this.world.roofCells(), this.revealed);
      this.entrances = exteriorEntrances(this.world, this.revealed);
      this.viewport = '';
    }
    const { width, height } = this.scene.cameras.main;
    const n = this.world.chunkSize;
    const bounds = visibleChunks(pixelX, pixelY, width, height, n * this.size, this.size);
    const view = [bounds.left, bounds.top, bounds.right, bounds.bottom].join(',');
    if (this.viewport === view) return;
    this.viewport = view;

    const active = new Set<string>();
    const beam = this.size * 12 / 32;
    this.eaves.clear();
    for (const [key, { x, y }] of this.surface) {
      const cx = Math.floor(x / n);
      const cy = Math.floor(y / n);
      if (cx < bounds.left || cx > bounds.right || cy < bounds.top || cy > bounds.bottom) continue;
      active.add(key);
      const frame = roofFrame(this.surface, x, y);
      const px = x * this.size;
      const py = y * this.size;
      const tile = this.tiles.get(key);
      if (tile) {
        if (tile.texture.key !== frame) tile.setTexture(frame);
      } else {
        const image = this.scene.add.image(px, py - this.size - beam, frame)
          .setOrigin(0).setDisplaySize(this.size, this.size).setDepth(depth);
        this.tiles.set(key, image);
      }
      // The ridge starts 12 px above the rear wall cell. A matching fascia
      // covers the remaining strip below the front row, including doorways.
      if (!this.surface.has(cellKey(x, y + 1))) {
        this.eaves.fillStyle(0x602d1c).fillRect(px, py - beam, this.size, beam);
        this.eaves.fillStyle(0x995023).fillRect(px, py - beam + 2, this.size, 4);
        this.eaves.fillStyle(0x391c1b).fillRect(px, py - 2, this.size, 2);
      }
    }
    for (const entrance of this.entrances) {
      if (active.has(cellKey(entrance.x, entrance.y + 1))) this.drawEntrance(entrance, beam);
    }
    for (const [key, image] of this.tiles) {
      if (active.has(key)) continue;
      image.destroy();
      this.tiles.delete(key);
    }
  }

  // Render a small wooden threshold flush with the roof edge. The dark
  // recess identifies an open passage, the brass latch a closed door.
  private drawEntrance({x, y, edge, open}: Entrance, beam: number): void {
    const px = x * this.size;
    const py = y * this.size;
    const strip = (u: number, v: number, w: number, h: number, color: number) => {
      this.eaves.fillStyle(color);
      if (edge === 'north') this.eaves.fillRect(px + u, py - beam + v, w, h);
      else this.eaves.fillRect(px + (edge === 'west' ? v : this.size - v - h), py + u, h, w);
    };
    strip(4, 0, 24, 12, 0x391c1b);
    strip(6, 2, 20, 8, 0xffbe67);
    strip(8, 2, 16, 8, open ? 0x211619 : 0x884022);
    if (!open) {
      strip(8, 2, 16, 2, 0xc77836);
      strip(18, 4, 4, 4, 0xffd764);
    }
  }

  destroy(): void {
    for (const image of this.tiles.values()) image.destroy();
    this.tiles.clear();
    this.eaves.destroy();
    this.surface.clear();
    this.revealed.clear();
  }
}
