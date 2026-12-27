import type { RestPose } from '../ui/vitals';
import type Phaser from 'phaser';
import { applySwimCrop, type SwimState } from '../entities/swim';
import { heldItem } from './heldItems';
import { handSocket, strikePhase } from './sockets';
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

function registerPose(scene: Phaser.Scene, view: Direction, frame: number, slug: string, phase: number) {
  const item = heldItem(slug);
  const key = `traveller-${view}-${frame}-${item ? slug : ''}-${phase}`;
  const pad = item || phase ? 12 : 0;
  texture(scene, key, 16 + pad * 2, 16 + pad * 2, ctx => {
    ctx.translate(pad, pad);
    const left = Number(frame === 1), right = Number(frame === 2);
    const side = view === 'side', lift = left + right;
    const grip = handSocket(view, frame, phase);
    const drawHand = () => {
      if (item) {
        // Sample the source backwards so diagonal handles stay solid.
        const angle = grip.angle * Math.PI / 180;
        const c = Math.cos(angle), s = Math.sin(angle);
        const radius = Math.max(item.rows.length, item.rows[0].length);
        for (let y = -radius; y <= radius; y++) {
          for (let x = -radius; x <= radius; x++) {
            const row = item.rows[item.gripY + Math.round(y * c - x * s)];
            const pixel = row?.[item.gripX + Math.round(x * c + y * s)];
            if (!pixel || pixel === ' ') continue;
            ctx.fillStyle = item.palette[pixel];
            ctx.fillRect(grip.x + x, grip.y + y, 1, 1);
          }
        }
      }
      pixels(ctx, palette, ['ooo', 'ffb', 'obo'], grip.x - 1, grip.y - 1);
    };
    const boot = ['ppp', 'ppp', 'ttto', 'oooo'];
    pixels(ctx, palette, boot, side ? 6 - 3 * lift : 4, 12 - left);
    pixels(ctx, palette, boot, side ? 7 + 2 * lift : 9, 12 - right);
    if (grip.behind && (item || phase)) drawHand();
    pixels(ctx, palette, tunic, 4, 8 - lift);
    const arm = ['dld', 'lrd', 'rrd', 'odd', 'ffb', 'obo'];
    if (!side && (view === 'front' || (!item && !phase))) pixels(ctx, palette, arm, 1 + left, 8 - right * 2);
    if (!side && (view === 'back' || (!item && !phase))) pixels(ctx, palette, arm, 12 - right, 8 - left * 2);
    if (item || phase) {
      for (let i = 0; i < 6; i++) {
        const x = Math.round(grip.shoulderX + (grip.x - grip.shoulderX) * i / 6);
        const y = Math.round(grip.shoulderY + (grip.y - grip.shoulderY) * i / 6);
        pixels(ctx, palette, ['dld', 'ord'], x - 1, y - 1);
      }
    } else if (side) pixels(ctx, palette, arm, 6 + 3 * (left - right), 8 - lift);
    pixels(ctx, palette, heads[view], 3, 1 - lift);
    if (!grip.behind && (item || phase)) drawHand();
  });
  return key;
}

/** Local and remote actors share distance-based frames and the same waterline. */
export class AvatarPose {
  private readonly shadow: Phaser.GameObjects.Image;
  private lastX: number;
  private lastY: number;
  private distance = 0;
  private facing: Facing = { x: 0, y: 1 };

  constructor(private readonly sprite: Phaser.GameObjects.Image, private readonly size: number) {
    this.lastX = sprite.x;
    this.lastY = sprite.y;
    this.shadow = sprite.scene.add.image(sprite.x, sprite.y, SHADOW)
      .setDisplaySize(size * 0.875, size * 0.25).setAlpha(0.34).setDepth(2).setVisible(sprite.visible);
    sprite.once('destroy', () => this.shadow.destroy());
  }

  rest?: RestPose;
  private resting = false;
  mainHand = '';
  private attack?: { start: number; facing: Facing; hand: string };

  strike(facing: Facing, hand = this.mainHand) {
    this.attack = { start: this.sprite.scene.time.now, facing: { ...facing }, hand };
    this.facing = this.attack.facing;
  }

  update(swim: SwimState, facing?: Facing): void {
    const { sprite, size } = this;
    const dx = sprite.x - this.lastX;
    const dy = sprite.y - this.lastY;
    this.lastX = sprite.x;
    this.lastY = sprite.y;

    const rest = this.rest;
    if (rest?.kind) {
      this.resting = true;
      const sitting = ['chair','campfire','sit'].includes(rest.kind);
      const ground = ['sit','sleep','campfire'].includes(rest.kind);
      // Offset only the drawing. The collision body and camera stay beside the bed.
      const x = ground ? sprite.x : (rest.x+.5)*size;
      const y = ground ? sprite.y : (rest.y+.5)*size;
      const key = sitting ? 'traveller-sitting' : 'traveller-sleeping';
      texture(sprite.scene,key,16,16,ctx => {
        pixels(ctx,palette,tunic,4,8);
        pixels(ctx,palette,['ffdddddddff','pprrrrrrrpp','ttt     ttt'],3,11);
        pixels(ctx,palette,heads.front,3,1);
        if (!sitting) pixels(ctx,palette,['eeffee'],5,5);
      });
      sprite.setTexture(key).setCrop().setFlipX(false).setDisplaySize(size,size);
      sprite.setOrigin(.5+(sprite.x-x)/size,.5+(sprite.y-y)/size);
      sprite.setAngle(rest.kind === 'sleep' ? -90 : 0);
      sprite.setDepth(actorDepth(y+size/2));
      this.shadow.setVisible(false);
      return;
    }
    if (this.resting) {
      sprite.setOrigin(.5).setAngle(0);
      this.resting = false;
    }
    const delta = Math.hypot(dx, dy);
    const moving = delta > 0.05 && delta < size * 4;
    if (facing) this.facing = facing;
    else if (moving) this.facing = Math.abs(dx) > Math.abs(dy) ? { x: dx, y: 0 } : { x: 0, y: dy };
    this.distance = moving && !swim.inWater ? (this.distance + delta) % size : 0;
    const phase = this.attack && !swim.inWater ? strikePhase(sprite.scene.time.now - this.attack.start) : 0;
    if (!phase) this.attack = undefined;
    const look = this.attack?.facing ?? this.facing;
    const hand = swim.inWater && this.mainHand !== 'torch' ? '' : this.attack?.hand ?? this.mainHand;
    const key = registerPose(sprite.scene, direction(look), phase ? 0 : walkFrame(this.distance, size), hand, phase);
    if (sprite.texture.key !== key) sprite.setTexture(key);
    sprite.setFlipX(look.x < 0);
    const foot = sprite.y + size / 2;
    const depth = actorDepth(foot);
    if (sprite.depth !== depth) sprite.setDepth(depth);
    this.shadow.setPosition(sprite.x, foot - size / 16).setVisible(sprite.visible && !swim.inWater);
    applySwimCrop(sprite, size * sprite.frame.width / 16, swim.clipBottom);
  }
}
