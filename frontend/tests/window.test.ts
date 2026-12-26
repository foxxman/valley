import test from 'node:test';
import assert from 'node:assert/strict';
import { centerOf, contains, JournalWindow } from '../src/game/map/window';
import { ChunkWorld } from '../src/game/world/chunkWorld';

test('negative and fractional player coordinates share SQL half-open bounds', () => {
  const center = centerOf({x: -0.5, y: 512});
  assert.deepEqual(center, {cx: -1, cy: 1});
  assert.ok(contains(center, -96, -64));
  assert.ok(contains(center, 79, 111));
  assert.ok(!contains(center, 80, 111));
  assert.ok(!contains(center, -97, -64));
});

test('in-flight patches win over HTTP and a distant window evicts overrides', async () => {
  const world = new ChunkWorld(1);
  const event = {x: 100, y: 0, layers: {tree: null, durability: null}};
  const stale = {x: 100, y: 0, layers: {tree: 'present', durability: '9'}};
  const calls: number[] = [];
  const at = (cx: number) => ({x: cx * 512, y: 0});
  const win = new JournalWindow(at(0), async ({cx}) => {
    calls.push(cx);
    return {ok: true, data: {cells: [stale]}};
  }, (c, cells) => world.replaceWindow(c, cells));
  win.update(at(1), 0);
  win.update(at(2), 1);
  win.update(at(2), 2);
  assert.equal(win.accept(event), false);
  await Promise.resolve();
  assert.equal(win.accept(event), true);
  assert.equal(world.hasTreeAt(100, 0), false);
  assert.deepEqual(world.damagedCells(), []);
  win.update(at(15), 3);
  await Promise.resolve();
  assert.equal(win.accept(event), false);
  assert.deepEqual(calls, [2, 15]);
  assert.equal(world.hasTreeAt(100, 0), new ChunkWorld(1).hasTreeAt(100, 0));
});

test('refresh after subscribing, retry errors, ignore late responses after shutdown', async () => {
  let calls = 0, writes = 0;
  const p = {x: 272, y: 272};
  const win = new JournalWindow(p, async () => ++calls === 1
    ? {ok: false, code: 'unknown', status: 0, message: ''}
    : {ok: true, data: {cells: []}}, () => writes++);
  win.reconnect();
  win.update(p, 1);
  await Promise.resolve();
  win.update(p, 1000);
  assert.equal(calls, 1);
  win.update(p, 2100);
  await Promise.resolve();
  assert.equal(writes, 1);
  win.reconnect();
  win.update(p, 2200);
  win.close();
  await Promise.resolve();
  assert.equal(calls, 3);
  assert.equal(writes, 1);
});
