import assert from 'node:assert/strict';
import test from 'node:test';
import { initialPosition } from '../src/game/map/position';

test('resume distinguishes new players from zero or negative coordinates', () => {
  assert.deepEqual(initialPosition(null), { x: 272, y: 272 });
  assert.deepEqual(initialPosition({ x: 0, y: -598.125 }), { x: 0, y: -598.125 });
  for (const x of [NaN, Infinity, -10000001]) assert.throws(() => initialPosition({ x, y: 0 }));
});
