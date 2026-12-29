import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { worldKeys } from '../src/game/ui/worldKeys';
import { guideOpen, movementMode, menuOpen } from '../src/game/ui/pause';
import { placementKey } from '../src/game/placement/rules';
import { storageOpen } from '../src/game/storage/rules';
import { inventoryOpenKey } from '../src/game/inventory/open';
import { craftOpenKey } from '../src/game/craft/open';

test('short taps survive keyup between frames and never carry over from menus', t => {
  const { window } = new JSDOM();
  t.after(() => window.close());
  const flags = new Set<string>();
  const registry = { get: (key: string) => flags.has(key) };
  const opened: string[] = [];
  const keys = worldKeys(registry, {
    onMenu: () => opened.push('menu'),
    onGuide: () => opened.push('guide'),
    onToggleInventory: () => opened.push('inventory'),
    onToggleCraft: () => opened.push('craft'),
  });
  window.addEventListener('keydown', keys.keydown);
  function tap(code: string, options: KeyboardEventInit = {}) {
    window.dispatchEvent(new window.KeyboardEvent('keydown', { code, ...options }));
    window.dispatchEvent(new window.KeyboardEvent('keyup', { code }));
  }
  tap('KeyE');
  assert.equal(keys.takeAction(), 'use');
  assert.equal(keys.takeAction(), undefined);
  tap('KeyX');
  assert.equal(keys.takeAction(), 'dismantle');
  tap('KeyE');
  tap('KeyZ', {key:'я'});
  assert.equal(keys.takeAction(), 'sleep');
  tap('KeyC', {key:'с'});
  assert.equal(keys.takeAction(), 'sit');
  tap('KeyB');
  assert.equal(keys.takeAction(), 'bed');
  tap('KeyT');
  assert.equal(keys.takeAction(), 'talk');
  tap('KeyC', {ctrlKey:true});
  assert.equal(keys.takeAction(), undefined);
  tap('KeyE');
  tap('KeyI', { key: 'ш' });
  tap('KeyI', { repeat: true });
  tap('KeyF', { ctrlKey: true });
  tap('KeyF', { isComposing: true });
  assert.equal(keys.takeAction(), undefined);

  tap('KeyJ', {ctrlKey:true});
  tap('KeyJ', {repeat:true});
  tap('KeyE');
  const open = new window.KeyboardEvent('keydown', {code:'KeyJ', key:'о', cancelable:true});
  window.dispatchEvent(open);
  assert.equal(open.defaultPrevented, true);
  assert.equal(keys.takeAction(), undefined);
  tap('Escape', { repeat: true });
  tap('Escape', { altKey: true });
  tap('Escape', { isComposing: true });
  tap('KeyE');
  tap('Escape');
  assert.equal(keys.takeAction(), undefined);
  for (const flag of [guideOpen, 'personOpen', menuOpen, placementKey, storageOpen, inventoryOpenKey, craftOpenKey]) {
    flags.add(flag);
    assert.equal(movementMode(registry), flag === placementKey ? 'placing' : 'paused');
    tap('KeyE');
    tap('KeyX');
    tap('KeyZ');
    tap('KeyC');
    tap('Escape');
    tap('KeyJ');
    tap('KeyF');
    flags.delete(flag);
    assert.equal(keys.takeAction(), undefined);
  }
  assert.deepEqual(opened, ['inventory', 'guide', 'menu', 'craft', 'craft']);
});

test('walking wakes on a short press before Phaser captures the key, without consuming movement', t => {
  const { window } = new JSDOM();
  t.after(() => window.close());
  const flags = new Set<string>();
  const keys = worldKeys({ get: key => flags.has(key) }, {
    onToggleInventory() {}, onToggleCraft() {},
  });
  window.addEventListener('keydown', keys.wakeOnMove, true);
  window.addEventListener('keydown', event => {
    assert.equal(event.defaultPrevented, false);
    event.preventDefault();
  });
  function tap(code: string, options: KeyboardEventInit = {}) {
    window.dispatchEvent(new window.KeyboardEvent('keydown', { code, cancelable: true, ...options }));
    window.dispatchEvent(new window.KeyboardEvent('keyup', { code }));
  }
  for (const code of ['KeyW', 'KeyA', 'KeyS', 'KeyD', 'ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown']) {
    tap(code);
    assert.equal(keys.takeAction(), 'wake', code);
    assert.equal(keys.takeAction(), undefined);
    tap(code, { repeat: true });
    assert.equal(keys.takeAction(), undefined);
  }
  tap('KeyW', { key: 'ц', shiftKey: true });
  tap('KeyD');
  assert.equal(keys.takeAction(), 'wake');
  assert.equal(keys.takeAction(), undefined);
  for (const flag of [guideOpen, 'personOpen', menuOpen, placementKey, storageOpen, inventoryOpenKey, craftOpenKey]) {
    flags.add(flag);
    tap('ArrowDown');
    tap('KeyA');
    flags.delete(flag);
    assert.equal(keys.takeAction(), undefined, flag);
  }
  for (const options of [{ ctrlKey: true }, { altKey: true }, { metaKey: true }, { isComposing: true }])
    tap('KeyS', options);
  for (const code of ['ShiftLeft', 'Space', 'KeyQ', 'Digit1']) tap(code);
  assert.equal(keys.takeAction(), undefined);
  tap('KeyW');
  flags.add(menuOpen);
  assert.equal(keys.takeAction(), undefined);
});
