import type Phaser from 'phaser';
import { createRng } from '../../utils/rng';
import { actorDepth, coversActor } from './depth';
import { pixels, texture } from './pixels';

const crowns = [
  ['#34552f', '#467131', '#649334', '#84b53e', '#aad354'],
  ['#284d39', '#32603e', '#488447', '#67a84b', '#94c659'],
  ['#42572b', '#5a7633', '#7c9a35', '#9fbb41', '#c5dc64'],
  ['#254e42', '#2a6950', '#38865a', '#56a565', '#81bf70'],
];

const trunk = [
  'dhlm    dhmd',
  ' dhlm  dhmd ',
  '  dlmddhmd  ',
  '   dhlmmd   ',
  '   dhlmmd   ',
  '   dhlmmd   ',
  '   dhmlmd   ',
  '  dlhmlmmd  ',
  '  dhllmmmd  ',
  ' dhldlmmdmd ',
  'dlddmmdmddmd',
];
export const SHADOW = 'ground-shadow';
const treeKey = (type: number) => `canopy-${type}`;

/** Overlapping rounded branches with a darker underside and a sunlit upper edge. */
function leaves(
  ctx: CanvasRenderingContext2D, colors: string[], rng: () => number,
  cx: number, cy: number, radius: number, lit: boolean,
): void {
  for (let dy = -radius; dy <= radius; dy++) {
    const span = Math.floor(Math.sqrt((radius + 0.25) ** 2 - dy ** 2));
    for (let dx = -span; dx <= span; dx++) {
      const edge = Math.hypot(dx, dy) > radius - 0.7;
      const light = (dx * 0.45 + dy) / radius;
      let tone = light > 0.45 ? 1 : light < -0.36 ? 3 : 2;
      if (lit && light < 0.4) tone++;
      if (rng() < 0.12) tone--;
      ctx.fillStyle = colors[edge ? 0 : Math.max(1, tone)];
      ctx.fillRect(cx + dx, cy + dy, 1, 1);
    }
  }
}

export function registerTrees(scene: Phaser.Scene): void {
  texture(scene, SHADOW, 16, 6, (ctx) => {
    pixels(ctx, { s: '#223a30' }, [
      '    ssssssss',
      '  ssssssssssss',
      'ssssssssssssssss',
      'ssssssssssssssss',
      '  ssssssssssss',
      '    ssssssss',
    ]);
  });
  crowns.forEach((colors, type) => {
    const conifer = type === 3;
    const width = conifer ? 22 : 26;
    const height = conifer ? 38 : 32;
    texture(scene, treeKey(type), width, height, (ctx) => {
      const rng = createRng(87 + type * 2027);
      pixels(ctx, { d: '#674233', m: '#8c5635', l: '#b77a41', h: '#e3a959' },
        trunk, width / 2 - 6, height - trunk.length);
      if (conifer) {
        for (let tier = 0; tier < 4; tier++) {
          const radius = 10 - tier * 2;
          const base = 30 - tier * 6;
          for (let row = 0; row < 12; row++) {
            const span = Math.round(radius * row / 11);
            for (let x = -span; x <= span; x++) {
              const y = base - 11 + row + Math.floor(Math.abs(x) / 3);
              const edge = Math.abs(x) === span || row === 11;
              const tone = row > 9 ? 1 : x < 0 ? 3 : 2;
              ctx.fillStyle = colors[edge ? 0 : tone + (rng() < 0.17 ? 1 : 0)];
              ctx.fillRect(11 + x, y, 1, 1);
            }
          }
        }
      } else {
        leaves(ctx, colors, rng, 13, 17, 8, false);
        leaves(ctx, colors, rng, 18, 14, 7, false);
        leaves(ctx, colors, rng, 7, 15, 7, false);
        leaves(ctx, colors, rng, 13, 8, 8, true);
        leaves(ctx, colors, rng, 8, 10, 5, true);
        if (type === 2) {
          for (const [x, y] of [[5, 14], [13, 7], [19, 14], [11, 20]]) {
            pixels(ctx, { o: '#944222', r: '#ea682d', h: '#ffce65' }, ['hr', 'ro', ' o'], x, y);
          }
        }
      }
    });
  });
}

/** Only crowns close enough to hide the local avatar are translucent. */
export class TreeLayer {
  private readonly trees = new Map<string, Phaser.GameObjects.Image>();
  private readonly faded = new Set<Phaser.GameObjects.Image>();

  place(scene: Phaser.Scene, tx: number, ty: number, size: number, hash: number) {
    const x = (tx + 0.5) * size;
    const foot = (ty + 0.875) * size;
    const shadow = scene.add.image(x, foot - size / 8, SHADOW)
      .setDisplaySize(size * 1.375, size * 0.375).setAlpha(0.32).setDepth(2);
    const tree = scene.add.image(x, foot, treeKey(hash % crowns.length))
      .setOrigin(0.5, 1).setScale(size / 16).setDepth(actorDepth(foot));
    const key = `${tx},${ty}`;
    this.trees.set(key, tree);
    tree.once('destroy', () => {
      this.trees.delete(key);
      this.faded.delete(tree);
    });
    return [shadow, tree];
  }

  reveal(x: number, y: number, size: number): void {
    for (const tree of this.faded) tree.setAlpha(1);
    this.faded.clear();
    const tx = Math.floor(x / size);
    const ty = Math.floor(y / size);
    for (let i = tx - 1; i <= tx + 1; i++) {
      for (let j = ty; j <= ty + 2; j++) {
        const tree = this.trees.get(`${i},${j}`);
        if (tree && coversActor(tree.x, tree.y, tree.displayWidth, tree.displayHeight, x, y, size)) {
          tree.setAlpha(0.42);
          this.faded.add(tree);
        }
      }
    }
  }
}
