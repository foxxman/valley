import type Phaser from 'phaser';
import { pixels, texture } from './pixels';

const bubble = [
  '  ddddddd  ',
  ' dwwwwwwwd ',
  'dwppppppppd',
  'dppdpdpdppd',
  'dpppppppppd',
  ' dspppppsd ',
  '  ddspsdd  ',
  '    dsd    ',
  '     d     ',
];
const palette = { d: '#3d261e', w: '#fff6d4', p: '#ffe2a0', s: '#da8b4a' };
const iconWidth = bubble[0].length * 2;
const iconHeight = bubble.length * 2;
const gap = 3;

export class Nameplate {
  icon?: Phaser.GameObjects.Image;
  readonly label: Phaser.GameObjects.Text;
  private active = false;
  x = 0;
  y = 0;

  constructor(
    private readonly scene: Phaser.Scene,
    name: string,
  ) {
    this.label = scene.add
      .text(0, 0, name, {
        fontFamily: '"Pixelify Sans",monospace',
        fontSize: '12px',
        color: '#fff3cf',
        backgroundColor: '#221923cc',
        padding: { x: 3, y: 1 },
      })
      .setOrigin(0.5, 1)
      .setDepth(11);
  }

  update(x: number, y: number, talking: boolean) {
    this.active = talking;
    this.x = Math.round(x);
    this.y = Math.round(y);
    if (talking && !this.icon) {
      const key = 'conversation-bubble';
      texture(this.scene, key, bubble[0].length, bubble.length, (ctx) => pixels(ctx, palette, bubble));
      this.icon = this.scene.add
        .image(0, 0, key)
        .setDisplaySize(iconWidth, iconHeight)
        .setOrigin(0.5, 1)
        .setDepth(11.5);
    }
    this.icon?.setPosition(this.x, this.y).setVisible(talking && this.label.visible);
    this.label.setPosition(this.x, this.y - (talking ? iconHeight + gap : 0));
  }

  get talking() {
    return !!this.icon?.visible;
  }

  setVisible(visible: boolean) {
    this.label.setVisible(visible);
    this.icon?.setVisible(visible && this.active);
  }

  destroy() {
    this.icon?.destroy();
    this.label.destroy();
  }
}

type Box = { left: number; right: number; top: number; bottom: number };

function intersects(box: Box, x: number, bottom: number, width: number, height: number) {
  return (
    x + width / 2 + gap > box.left &&
    x - width / 2 < box.right + gap &&
    bottom > box.top &&
    bottom - height < box.bottom + gap
  );
}

// All anchors are in world pixels. Reserve bodies and bubbles before fitting
// captions so an unusually wide name cannot displace a conversation icon.
export function layoutNames(plates: Nameplate[], player?: { x: number; y: number }) {
  if (!plates.length) return;
  plates.sort((a, b) => a.y - b.y || a.x - b.x);
  const occupied: Box[] = [];
  function reserveBody(x: number, y: number) {
    occupied.push({ left: x - 12, right: x + 12, top: y, bottom: y + 34 });
  }
  if (player) reserveBody(player.x, player.y - 19);
  for (const plate of plates) reserveBody(plate.x, plate.y);
  for (const { x, y, talking, icon } of plates) {
    if (!talking || !icon) continue;
    // For a vertical queue the player in front occupies the bubble's
    // normal position. Try the nearest free shoulder on either side.
    let offset = 0;
    while (occupied.some((box) => intersects(box, x + offset, y, iconWidth, iconHeight))) {
      offset = offset >= 0 ? -offset - 26 : -offset;
    }
    icon.setPosition(x + offset, y);
    occupied.push({
      left: icon.x - iconWidth / 2,
      right: icon.x + iconWidth / 2,
      top: y - iconHeight - gap,
      bottom: y,
    });
  }

  for (const plate of plates) {
    const { label, x, y } = plate;
    const half = label.width / 2;
    let center = x;
    let bottom = y - (plate.talking ? iconHeight + gap : 0);
    for (const other of plates) {
      if (other === plate || Math.abs(other.y - y) >= label.height + gap) continue;
      // Split a crowded row at the midpoint between heads.
      const mid = (x + other.x) / 2;
      if (other.x > x) center = Math.min(center, Math.floor(mid - half - gap / 2));
      if (other.x < x) center = Math.max(center, Math.ceil(mid + half + gap / 2));
    }
    center = Math.round(Math.max(x - half + 4, Math.min(x + half - 4, center)));
    // Keep the name beside a displaced bubble, away from the upper actor.
    if (plate.talking && plate.icon && plate.icon.x !== x) {
      center = plate.icon.x + Math.sign(plate.icon.x - x) * Math.ceil(iconWidth / 2 + gap + half);
      bottom = y - 2;
    }
    // If the row above is occupied, try a side before jumping over a head.
    if (occupied.some((box) => intersects(box, center, bottom, label.width, label.height))) {
      const anchor = plate.talking && plate.icon ? plate.icon.x : x;
      const distance = Math.ceil((plate.talking ? iconWidth / 2 : 12) + gap + half);
      for (const side of [anchor - distance, anchor + distance]) {
        if (occupied.some((box) => intersects(box, side, y - 2, label.width, label.height))) continue;
        center = side;
        bottom = y - 2;
        break;
      }
    }
    // Each move clears at least one obstacle, including earlier captions.
    let previous;
    do {
      previous = bottom;
      for (const box of occupied) {
        if (intersects(box, center, bottom, label.width, label.height)) bottom = box.top - gap;
      }
    } while (bottom !== previous);
    label.setPosition(center, bottom);
    occupied.push({ left: center - half, right: center + half, top: bottom - label.height - gap, bottom });
  }
}
