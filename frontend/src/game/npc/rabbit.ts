import type Phaser from 'phaser';
import { pixels, texture } from '../visual/pixels';
import type { Npc } from './snapshot';

const fur = {
  d: '#624039', b: '#a56440', c: '#ce8550', l: '#edb06f',
  w: '#fff1ce', s: '#ddbc94', p: '#ed8d86', e: '#2b202c',
};

const heads = {
  side:  [' ddddd ', 'dlclccd', 'dcccecd', 'dbbcwwp', ' dbswwd'],
  front: [' ddddd ', 'dlclccd', 'decwced', 'dcwpwcd', ' dbwsd '],
  back:  [' ddddd ', 'dlclccd', 'dcccccd', 'dbcccbd', ' dbbbd '],
};
const ears = {
  up: [' d   d ', 'dld dcd', 'dpd dpd', 'dpd dpd', ' db bd '],
  relaxed: ['d    d ', 'cld dpd', ' dpdbpd', '  dbbd '],
  flat: ['ddddd   ', ' bppcdd ', '  dbbbbd'],
};

type Pose = 'sit' | 'watch' | 'bite' | 'leap';

/** Native 16×16 frame. The feet align at row 15 in all poses. */
export function rabbitFrame(scene: Phaser.Scene, facing: Npc['facing'], pose: Pose) {
  const view = facing === 'left' || facing === 'right' ? 'side' : facing === 'up' ? 'back' : 'front';
  const key = 'rabbit-' + view + '-' + pose;
  texture(scene, key, 16, 16, ctx => {
    const side = view === 'side', leap = pose === 'leap';
    const x = side ? 7 : 5;
    const y = { watch: 5, sit: 7, bite: 10, leap: 7 }[pose];
    if (leap && side) {
      pixels(ctx, fur, ['sbbd     cw', 'ddd       d'], 2, 14);
    } else {
      pixels(ctx, fur, ['dssb  wsd', ' ddd  dd '], 4, 14);
    }
    pixels(ctx, fur, [
      '  ddddd  ',
      ' dlclccd ',
      'dlcccccbd',
      'dcccbcswd',
      'dbcbbsswd',
      ' dbbbbss ',
    ], side ? 3 : 4, 9);
    const ear = side && (leap || pose === 'bite') ? ears.flat : pose === 'watch' ? ears.up : ears.relaxed;
    pixels(ctx, fur, ear, ear === ears.flat ? x - 4 : x, y - ear.length);
    pixels(ctx, fur, heads[view], x, y);
    if (view !== 'front') pixels(ctx, fur, [' ww ', 'wwww', ' ss '], side ? 1 : 6, 11);
  });
  return key;
}

export function rabbitPose(state: Extract<Npc, { kind: 'rabbit' }>['state'], distance: number, tile: number, time: number) {
  if (distance > 0) {
    const stride = state === 'flee' ? 1.5 * tile : 0.75 * tile;
    const height = Math.sin(Math.PI * ((distance % stride) / stride));
    return { pose: height > 0.4 ? 'leap' : 'sit', lift: Math.round(height * tile / 8) } as const;
  }
  if (state === 'graze') return { pose: time % 720 < 480 ? 'bite' : 'sit', lift: 0 } as const;
  const watch = state === 'alert' || state === 'cautious' || state === 'flee' || time % 3900 < 290;
  return { pose: watch ? 'watch' : 'sit', lift: 0 } as const;
}
