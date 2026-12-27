import type { Direction } from './walk';

export function strikePhase(ms: number) {
  return ms < 80 ? 1 : ms < 180 ? 2 : ms < 300 ? 3 : 0;
}

// Coordinates in the original 16px body. Angles are clockwise from upright.
export function handSocket(view: Direction, frame: number, phase: number) {
  const left = Number(frame === 1), right = Number(frame === 2);
  const side = view === 'side', back = view === 'back';
  const shoulderX = side ? 7 : back ? 2 : 13;
  const shoulderY = 9 - left - right;
  const restX = side ? 9 + 2 * (left - right) : back ? 2 + left : 13 - right;
  const restY = side ? 12 - left - right : 12 - 2 * (back ? right : left);
  const x = [restX, side ? 12 : shoulderX, side ? 13 : shoulderX, side ? 11 : shoulderX][phase];
  const y = [restY, 5, side ? 10 : back ? 5 : 14, side ? 11 : back ? 9 : 13][phase];
  const angles = side ? [50, -20, 94, 62] : back ? [-24, -65, -8, -35] : [24, 5, 148, 72];
  return { x, y, shoulderX, shoulderY, angle: angles[phase], behind: back };
}
