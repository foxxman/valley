import test from 'node:test';
import assert from 'node:assert/strict';
import { openGameChannel } from '../src/game/net/channel';
import { NpcManager } from '../src/game/npc/NpcManager';
import { rabbitPose } from '../src/game/npc/rabbit';
import { readNpcSnapshot, type Npc } from '../src/game/npc/snapshot';

const bunny: Npc = { kind: 'rabbit', id: 'r1', state: 'idle', facing: 'down', x: -10, y: 50 };

test('full NPC snapshot rejects invalid batches, accepts negative coordinates and empty areas', () => {
  const read = (npcs: unknown[]) => readNpcSnapshot({ tick: 1, npcs });
  assert.deepEqual(read([bunny])?.npcs, [bunny]);
  assert.deepEqual(read([])?.npcs, []);
  assert.equal(read([bunny, bunny]), null);
  for (const invalid of [null, { x: Infinity }, { id: '' }, { state: 'rogue' }, { target: { x: 2 } }]) {
    assert.equal(read([bunny, invalid && { ...bunny, id: 'r2', ...invalid }]), null);
  }
});

test('NPC stream is isolated by room and connection and accepts a fresh tick after reconnect', t => {
  let socket;
  let reconnect;
  const install = (name, value) => {
    const original = Object.getOwnPropertyDescriptor(globalThis, name);
    Object.defineProperty(globalThis, name, { configurable: true, value });
    t.after(() => {
      if (original) Object.defineProperty(globalThis, name, original);
      else Reflect.deleteProperty(globalThis, name);
    });
  };
  const noop = () => {};
  install('location', { protocol: 'http:', host: 'localhost' });
  install('window', { setTimeout(fn) { reconnect = fn; }, clearTimeout: noop });
  install('WebSocket', class { constructor() { socket = this; } close() {} });
  const frames: Npc[][] = [];
  const channel = openGameChannel({ gameId: 'g', selfId: 'me', x: 0, y: 0, onNpcs: frame => frames.push(frame),
    onPresence: noop, onSubscribed: noop, onChest: noop, onMap: noop });
  const send = (tick, room = 'game:g') => socket.onmessage({
    data: JSON.stringify({ type: 'npc_snapshot', room, payload: { tick, npcs: [bunny] } }),
  });
  send(9, 'game:other');
  send(8);
  send(6);
  socket.onclose();
  reconnect();
  send(0);
  channel.close();
  assert.deepEqual(frames, [[bunny], [], [bunny]]);
});

test('rabbit pose distinguishes grazing and alarm, jump height follows ground distance', () => {
  assert.equal(rabbitPose('graze', 0, 32, 100).pose, 'bite');
  assert.equal(rabbitPose('alert', 0, 32, 900).pose, 'watch');
  assert.equal(rabbitPose('wander', 12, 32, 0).lift, 4);
  assert.equal(rabbitPose('wander', 24, 32, 0).lift, 0);
});

test('NPC manager reuses images, smooths samples, keeps a grounded shadow and clears both on removal', () => {
  const images = [];
  const scene = {
    textures: { exists: () => true },
    add: { image: (x, y, key) => {
      const image = {
        x, y, texture: { key }, destroyed: false,
        setDisplaySize() { return this; }, setOrigin() { return this; }, setAlpha() { return this; },
        setVisible(v) { this.visible = v; return this; },
        setPosition(x, y) { this.x = x; this.y = y; return this; },
        setFlipX() { return this; }, setTexture(k) { this.texture.key = k; return this; },
        setDepth(d) { this.depth = d; return this; }, destroy() { this.destroyed = true; },
      };
      images.push(image);
      return image;
    } },
  };
  const manager = new NpcManager(scene, 32);
  manager.replace([bunny]);
  manager.update(0, 16, null, bunny);
  const [sprite, shadow] = images;
  const depth = sprite.depth;
  manager.replace([{ ...bunny, state: 'wander', x: 14 }]);
  manager.update(50, 50, null, bunny);
  assert.equal(images.length, 2);
  assert.equal(sprite.x, 2);
  assert.equal(shadow.x, sprite.x);
  assert.equal(sprite.y, 54);
  assert.equal(shadow.y, 56);
  assert.equal(sprite.depth, depth);
  manager.update(100, 50, { hiddenAt: () => true }, bunny);
  assert.equal(sprite.visible || shadow.visible, false);
  manager.update(200, 100, null, bunny);
  assert.equal(sprite.x, 14);
  manager.replace([]);
  assert.ok(images.every(image => image.destroyed));
  manager.replace([bunny]);
  manager.destroy();
  assert.ok(images.every(image => image.destroyed));
});
