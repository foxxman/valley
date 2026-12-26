import test from 'node:test';
import assert from 'node:assert/strict';
import { visibleChunks } from '../src/game/visual/viewport';

test('camera covers the far edge of the screen and overhanging crowns at chunk boundaries', () => {
  assert.equal(visibleChunks(434, 266, 1280, 720, 512, 32).right, 2);
  for (const x of [-513, -1, 0, 511, 1024]) {
    for (const width of [800, 1280, 1920, 3840]) {
      const b = visibleChunks(x, -x, width, 1080, 512, 32);
      assert.ok(b.left * 512 <= x - width / 2 - 64);
      assert.ok((b.right + 1) * 512 > x + width / 2 + 64);
      assert.ok((b.bottom + 1) * 512 > -x + 540 + 64);
      assert.ok(b.top * 512 <= -x - 540 - 64);
    }
  }
});
