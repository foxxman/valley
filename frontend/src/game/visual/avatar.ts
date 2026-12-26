import type Phaser from 'phaser';
import { applySwimCrop, type SwimState } from '../entities/swim';
import { actorDepth } from './depth';
import { pixels, texture } from './pixels';
import { SHADOW } from './trees';
import { direction, walkFrame, type Direction, type Facing } from './walk';

const palette = {
  o: '#663c2d', d: '#94502b', r: '#cc6429', l: '#ee8b39', y: '#ffd95e',
  b: '#ad793e', h: '#e6bc6d', a: '#ffde99', f: '#ffcc95', e: '#382933',
  p: '#594351', t: '#875137',
};

const heads = {
  front: [
    '  bbbbbb  ',
    ' bhaaaahb ',
    ' bhahhhhb ',
    ' bhhffhhb ',
    ' bfeffefb ',
    ' bffffffb ',
    '  bbffbb  ',
  ],
  back: [
    '  bbbbbb  ',
    ' bhaaaahb ',
    ' bhahhhhb ',
    'bhahhhhhhb',
    'bhhhbhhhhb',
    'bhhbhhbhhb',
    'bbhbhhbhbb',
  ],
  side: [
    '   bbbbb  ',
    '  baaaahb ',
    ' bahhhhhhb',
    ' bhhhbbff ',
    'bhhbhffef ',
    'bhhbhfffff',
    'bhhbbfff  ',
  ],
};

const tunic = [
  'dllllrrrd',
  'olrrrrrdo',
  'orrrrrrdo',
  'otttyttto',
  'odrrrdddo',
];

const poseKey = (view: Direction, frame: number) => `traveller-${view}-${frame}`;

function registerPoses(scene: Phaser.Scene): void {
  for (const view of ['front', 'back', 'side'] as const) {
    for (const frame of [0, 1, 2]) {
      texture(scene, poseKey(view, frame), 16, 16, (ctx) => {
        const left = frame === 1 ? 1 : 0;
        const right = frame === 2 ? 1 : 0;
        const side = view === 'side';
        const lift = left + right;
        const boot = ['ppp', 'ppp', 'ttto', 'oooo'];
        pixels(ctx, palette, boot, side ? 6 - 3 * lift : 4, 12 - left);
        pixels(ctx, palette, boot, side ? 7 + 2 * lift : 9, 12 - right);
        pixels(ctx, palette, tunic, 4, 8 - lift);
        const arm = ['dld', 'lrd', 'rrd', 'odd', 'ffb', 'obo'];
        if (side) {
          pixels(ctx, palette, arm, 6 + 3 * (left - right), 8 - lift);
        } else {
          pixels(ctx, palette, arm, 1 + left, 8 - right * 2);
          pixels(ctx, palette, arm, 12 - right, 8 - left * 2);
        }
        pixels(ctx, palette, heads[view], 3, 1 - lift);
      });
    }
  }
}

/** Local and remote actors share distance-based frames and the same waterline. */
export class AvatarPose {
  private readonly shadow: Phaser.GameObjects.Image;
  private lastX: number;
  private lastY: number;
  private distance = 0;
  private facing: Facing = { x: 0, y: 1 };

  constructor(private readonly sprite: Phaser.GameObjects.Image, private readonly size: number) {
    registerPoses(sprite.scene);
    this.lastX = sprite.x;
    this.lastY = sprite.y;
    this.shadow = sprite.scene.add.image(sprite.x, sprite.y, SHADOW)
      .setDisplaySize(size * 0.875, size * 0.25).setAlpha(0.34).setDepth(2);
    sprite.once('destroy', () => this.shadow.destroy());
  }

  update(swim: SwimState, facing?: Facing): void {
    const { sprite, size } = this;
    const dx = sprite.x - this.lastX;
    const dy = sprite.y - this.lastY;
    this.lastX = sprite.x;
    this.lastY = sprite.y;

    const delta = Math.hypot(dx, dy);
    const moving = delta > 0.05 && delta < size * 4;
    if (facing) this.facing = facing;
    else if (moving) this.facing = Math.abs(dx) > Math.abs(dy) ? { x: dx, y: 0 } : { x: 0, y: dy };
    this.distance = moving && !swim.inWater ? (this.distance + delta) % size : 0;
    const frame = walkFrame(this.distance, size);
    const key = poseKey(direction(this.facing), frame);
    if (sprite.texture.key !== key) sprite.setTexture(key);
    sprite.setFlipX(this.facing.x < 0);
    const foot = sprite.y + size / 2;
    const depth = actorDepth(foot);
    if (sprite.depth !== depth) sprite.setDepth(depth);
    this.shadow.setPosition(sprite.x, foot - size / 16).setVisible(!swim.inWater);
    applySwimCrop(sprite, size, swim.clipBottom);
  }
}
