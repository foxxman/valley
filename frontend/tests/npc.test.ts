import test from 'node:test';
import assert from 'node:assert/strict';
import { openGameChannel } from '../src/game/net/channel';
import { NpcManager } from '../src/game/npc/NpcManager';
import { rabbitPose } from '../src/game/npc/rabbit';
import { readNpcSnapshot, type Npc } from '../src/game/npc/snapshot';

const human: Npc = { kind: 'human', behavior: 'wanderer', id: 'h1', state: 'idle', facing: 'left', x: 16, y: 16 };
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

test('mixed NPC snapshots validate species-specific states and human behavior', () => {
  const read = npc => readNpcSnapshot({ tick: 1, npcs: [bunny, npc] });
  for (const state of ['idle', 'walk', 'swim']) {
    const npc = { ...human, state };
    assert.deepEqual(read(npc)?.npcs, [bunny, npc]);
  }
  assert.ok(read({ ...human, behavior: undefined }));
  assert.equal(read({ ...human, behavior: 'invalid' }), null);
  assert.equal(read({ ...human, state: 'flee' }), null);
  assert.equal(read({ ...human, kind: 'rabbit', state: 'swim' }), null);
});

test('NPC stream is isolated by room and connection and accepts a fresh tick after reconnect', async t => {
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
  install('fetch', async () => Response.json({ id: 'me' }));
  await reconnect();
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

function fakeScene() {
  const images = [];
  const scene = {
    textures: { exists: () => true },
    add: { image: (x, y, key) => {
      const image = {
        x, y, scene, frame: { width: 16, height: 16 }, texture: { key }, destroyed: false,
        once(event, handler) { if (event === 'destroy') this.onDestroy = handler; },
        setCrop(...values) { this.crop = values; return this; },
        setDisplaySize() { return this; }, setOrigin() { return this; }, setAlpha() { return this; },
        setVisible(v) { this.visible = v; return this; },
        setPosition(x, y) { this.x = x; this.y = y; return this; },
        setFlipX(flip) { this.flipX = flip; return this; }, setTexture(k) { this.texture.key = k; return this; },
        setDepth(d) { this.depth = d; return this; }, destroy() { this.destroyed = true; this.onDestroy?.(); },
      };
      images.push(image);
      return image;
    } },
  };
  return { scene, images };
}

test('NPC manager reuses images, smooths samples, keeps a grounded shadow and clears both on removal', () => {
  const { scene, images } = fakeScene();
  const manager = new NpcManager(scene, 32, {});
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

test('wanderer uses avatar poses, clips on the interpolated water tile and hides beneath roofs', () => {
  const { scene, images } = fakeScene();
  let deck = false;
  const world = { getTileAt: x => x <= 0 ? 'grass' : 'water', floorAt: () => deck ? 'wood-bridge' : null };
  const manager = new NpcManager(scene, 32, world);
  manager.replace([human, bunny]);
  manager.update(0, 16, null, human);
  const [sprite, shadow] = images;
  assert.equal(images.length, 4);
  assert.equal(sprite.texture.key, 'traveller-side-0--0');
  assert.ok(sprite.flipX && shadow.visible);
  const swimming = { ...human, x: 80, facing: 'right', state: 'swim' };
  manager.replace([swimming, bunny]);
  manager.update(16, 16, null, human);
  assert.equal(sprite.flipX, false);
  assert.ok(shadow.visible);
  assert.match(sprite.texture.key, /traveller-side-1/);
  manager.update(100, 84, null, human);
  assert.equal(sprite.x, 80);
  assert.deepEqual(sprite.crop, [0, 0, 16, 13]);
  assert.equal(shadow.visible, false);
  deck = true;
  manager.update(116, 16, null, human);
  assert.deepEqual(sprite.crop, []);
  assert.ok(shadow.visible);
  deck = false;
  manager.update(132, 16, null, human);
  assert.deepEqual(sprite.crop, [0, 0, 16, 13]);
  manager.replace([human]);
  manager.update(200, 100, { hiddenAt: () => true }, human);
  assert.equal(sprite.visible || shadow.visible, false);
  assert.ok(images[2].destroyed && images[3].destroyed);
  manager.update(300, 100, null, human);
  assert.ok(sprite.visible && shadow.visible);
  assert.deepEqual(sprite.crop, []);
  manager.destroy();
  assert.ok(images.every(image => image.destroyed));
});

test('black human markers follow interpolated tiles, exclude rabbits and disappear with the NPC', () => {
  const { scene } = fakeScene();
  const manager = new NpcManager(scene, 32, { getTileAt: () => 'grass', featureAt: () => null });
  manager.replace([bunny, human]);
  assert.deepEqual(manager.humanMarkers(), [{ tileX: 0, tileY: 0, color: 0x000000 }]);
  manager.replace([bunny, { ...human, state: 'walk', x: -16 }]);
  manager.update(25, 25, null, human);
  assert.equal(manager.humanMarkers()[0].tileX, 0);
  manager.update(100, 75, null, human);
  assert.deepEqual(manager.humanMarkers(), [{ tileX: -1, tileY: 0, color: 0x000000 }]);
  manager.replace([bunny]);
  assert.deepEqual(manager.humanMarkers(), []);
  manager.destroy();
});

test('persistent people expose a validated profile for both roles', () => {
  const person = {name:'Яр', task:'Спит', color:2, hand:'', rest:'sleep', x:-1, y:3, hasHome:false,
    health:100, stamina:80, max:90, fatigue:42, food:70, wood:0, stone:0};
  for (const behavior of ['resident','wanderer']) {
    const read = (patch = {}) => readNpcSnapshot({tick:1,npcs:[{...human,behavior,person:{...person,...patch}}]});
    assert.ok(read());
    for(const bad of [{food:101},{stamina:-1},{wood:0.5},{task:null},{x:NaN}]) assert.equal(read(bad), null);
  }
});
