import type Phaser from 'phaser';
import { createRng } from '../../utils/rng';
import { AssetKey } from '../assets';
import { GRASS_TONES, VARIANTS } from './variation';
import { pixels, texture } from './pixels';

export const grassKey = (tone: number, variant: number) => `meadow-${tone}-${variant}`;
export const shardKey = (variant: number) => `gravel-${variant}`;
export const rockKey = (variant: number) => `boulder-${variant}`;
export const INNER_TIP = 'shore-tip';
export const GLINT = 'glint';

const rockPalette = {
  o: '#526573', d: '#728494', m: '#8e9faa', l: '#b0c1c3', h: '#d3dfd5', s: '#2a493b54',
};

const boulders = [
  [
    '     oooooo',
    '   oohhhhhloo',
    '  ohhllllllmmo',
    ' ohlllllllmmmdo',
    ' ohllllllmmmddo',
    ' ohllllommldddo',
    ' ollllommlmdddo',
    'ollllooolmmdddoo',
    'olmloommllmddddo',
    'olmmommlmmddoddo',
    'ommmommmmddodddo',
    ' ommommmddodddos',
    ' oddoddddddddoos',
    '  oooooooodooss',
    '    sssssooss',
  ], [
    '',
    '   oooooo',
    '  ohhhhhloo',
    ' ohlllllllloo',
    'ohllllllmmlmmo',
    'ohlllllmmlmmmdo',
    'olllllmmllmmddo',
    'ollmmmmlmmmdddo',
    'olmmlmmmmmdddoo',
    ' ommmmmmddooommo',
    ' ommddooodmmmddo',
    '  ooommmmmmdddo',
    '  oddmmmddddddos',
    '   ooddddooooss',
    '    soooossss',
  ], [
    '      ooooo',
    '     ohhhllo',
    '   oohlllmlo',
    '  ohllllmmlmo',
    ' ohllllomllmmo',
    ' ollllmmlmmddo',
    ' olllmmlmmdddo',
    'olmmlmlmmdodddo',
    'olmlmmlmmdooodo',
    'olmmmlmmmomlmmoo',
    'ommmlmmddolmmdmo',
    ' ommmddddommmddo',
    ' odmmddddoddddos',
    '  oodddoooddoos',
    '   soooossooss',
  ], [
    '         ooo',
    '      ooohhlo',
    '     ohhlllmo',
    '    ohlllllmmo',
    '  oohllmmmmdmo',
    ' ohllllmoodddo',
    'ohlllmmoohhmmo',
    'olllmmoohlllmo',
    'olmmmoohllmmmdo',
    'ommmoolllmmdddo',
    'omdooommmmddddo',
    ' odddommdddddos',
    '  oooddddoooss',
    '    ooooosss',
  ], [
    '',
    '   ooooooo',
    '  ohhhhhllooo',
    ' ohlllllllhlmo',
    ' olllllmmllmmo',
    ' ollmmmdmmmmmdo',
    ' ommddooooddddo',
    '  ooohhlllmooo',
    ' oohllllllmmdo',
    'ohlllmmmmlmmmdo',
    'ollmmmmmddddddo',
    'ommmmmddooooodo',
    ' odddddoosssoo',
    '  ooooosss',
  ],
];

export const ROCK_VARIANTS = boulders.length;

export function registerGround(scene: Phaser.Scene): void {
  for (let tone = 0; tone < GRASS_TONES; tone++) {
    for (let v = 0; v < VARIANTS; v++) {
      texture(scene, grassKey(tone, v), 16, 16, (ctx) => {
        const rng = createRng(809 * v + 231);
        const tint = tone - 3;
        const color = (light: number) =>
          `rgb(${141 + tint * 4 + light},${196 + tint * 2 + light},${53 - tint * 2 + light})`;
        ctx.fillStyle = color(0);
        ctx.fillRect(0, 0, 16, 16);
        for (let i = 0; i < 7; i++) {
          ctx.fillStyle = color(rng() < 0.7 ? -8 : 8);
          ctx.fillRect(Math.floor(16 * rng()), Math.floor(16 * rng()), rng() < 0.5 ? 1 : 2, 1);
        }
        if (v < 2) {
          pixels(ctx, { d: color(-17), l: color(19) }, ['l l', 'dld', ' d '], 2 + v * 8, 4 + v * 6);
        }
      });
    }
  }
  boulders.forEach((rows, i) => texture(scene, rockKey(i), 16, 16, (ctx) => pixels(ctx, rockPalette, rows)));

  for (let v = 0; v < VARIANTS; v++) {
    texture(scene, shardKey(v), 16, 16, (ctx) => {
      const rng = createRng(1881 * v + 22);
      const x = 1 + Math.floor(rng() * 9);
      const y = 2 + Math.floor(rng() * 10);
      pixels(ctx, rockPalette, v % 2 ? [' hl', 'lmmd', 'sdds'] : [' ll', ' md', ' ss'], x, y);
      pixels(ctx, rockPalette, ['l', 'd'], x + 5, y > 7 ? y - 4 : y + 2);
      if (v > 3) pixels(ctx, rockPalette, ['hl', 'md'], x + 3, y > 7 ? y - 6 : y + 3);
    });
  }

  // Only the NW corner has shore pixels. The rest of an opaque inner
  // tile would otherwise erase the first corner or straight edge.
  texture(scene, INNER_TIP, 16, 16, (ctx) => {
    const source = scene.textures.get(AssetKey.ShoreCornerInner).getSourceImage();
    if (source instanceof HTMLImageElement || source instanceof HTMLCanvasElement) {
      ctx.drawImage(source, 0, 0, 6, 6, 0, 0, 6, 6);
    }
  });

  const widths = [0, 1, 2, 4, 3, 2, 1, 0];
  const frames = widths.map((width, i) => {
    const key = `${GLINT}-${i}`;
    texture(scene, key, 16, 16, (ctx) => {
      ctx.fillStyle = i === 3 ? '#e0fdfa' : '#bce8e9';
      ctx.fillRect(5 + Math.floor(i / 2), 8, width, 1);
      if (width > 2) ctx.fillRect(7, 10, 1, 1);
    });
    return { key };
  });
  if (!scene.anims.exists(GLINT)) scene.anims.create({ key: GLINT, frames, frameRate: 4, repeat: -1 });
}
