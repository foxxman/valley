import type { Cell } from './plan';

// A fresh press must begin in the room. Leaving the tile or opening a menu
// requires releasing R before another attempt (R also rotates placement).
export class RoofRemoval {
  private pressed = false;
  private start?: Cell & { time: number };

  update(time: number, down: boolean, tile: Cell | null) {
    if (down && !this.pressed && tile) this.start = {...tile, time};
    this.pressed = down;
    if (!down || !tile || this.start?.x !== tile.x || this.start.y !== tile.y) {
      this.start = undefined;
      return 0;
    }
    const progress = Math.min(1, (time - this.start.time) / 1500);
    if (progress === 1) this.start = undefined;
    return progress;
  }
}
