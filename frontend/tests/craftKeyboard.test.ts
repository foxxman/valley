import test from 'node:test';
import assert from 'node:assert/strict';
import { craftKey } from '../src/game/craft/keyboard';

test('craft arrows follow visible rows and stop at list edges', () => {
  for (const code of ['ArrowUp', 'ArrowLeft']) {
    assert.equal(craftKey(code, false, 1, 2), 0);
    assert.equal(craftKey(code, true, 0, 2), 'ignore');
  }
  for (const code of ['ArrowDown', 'ArrowRight']) {
    assert.equal(craftKey(code, false, 0, 2), 1);
    assert.equal(craftKey(code, true, 1, 3), 2);
    assert.equal(craftKey(code, false, 1, 2), 'ignore');
    assert.equal(craftKey(code, false, -1, 0), 'ignore');
  }
});

test('craft once per Enter press and leave menu shortcuts to Phaser', () => {
  for (const code of ['Enter', 'NumpadEnter']) {
    assert.equal(craftKey(code, false, 1, 2), 'create');
    assert.equal(craftKey(code, true, 1, 2), 'ignore');
    assert.equal(craftKey(code, false, -1, 0), 'ignore');
  }
  for (const code of ['Escape', 'KeyF', 'KeyI']) assert.equal(craftKey(code, false, 0, 2), null);
});
