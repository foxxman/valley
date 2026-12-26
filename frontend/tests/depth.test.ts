import { direction, walkFrame } from '../src/game/visual/walk';
import test from 'node:test';
import assert from 'node:assert/strict';
import { actorDepth, coversActor } from '../src/game/visual/depth';

test('depth follows feet and stays between ground and HUD for negative and positive Y', () => {
  for (const y of [-1e10, -40, 0, 128, 1e10]) {
    assert.ok(2 < actorDepth(y) && actorDepth(y) < 9);
    assert.ok(actorDepth(y) < actorDepth(y + 1));
  }
});

test('only overlapping crowns in front of the player fade', () => {
  const covered = (x: number, y: number) => coversActor(16, 28, 52, 64, x, y, 32);
  assert.ok(covered(16, -16));
  assert.ok(covered(48, -16));
  assert.ok(!covered(16, -56));
  assert.ok(!covered(16, 48));
  assert.ok(!covered(80, -16));
});

test('walking uses distance, two alternating feet and three views mirrored horizontally', () => {
  assert.deepEqual([0, 8, 16, 24, 32].map(d => walkFrame(d, 32)), [0, 1, 0, 2, 0]);
  assert.equal(direction({x: 0, y: 1}), 'front');
  assert.equal(direction({x: 0, y: -1}), 'back');
  assert.equal(direction({x: -1, y: 0}), 'side');
  assert.equal(direction({x: 1, y: 0}), 'side');
});
