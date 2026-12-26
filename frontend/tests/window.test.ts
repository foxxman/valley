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
  const event = {revision: 1, x: 100, y: 0, layers: {tree: null, durability: null}};
  const stale = {x: 100, y: 0, layers: {tree: 'present', durability: '9'}};
  const calls: number[] = [];
  const at = (cx: number) => ({x: cx * 512, y: 0});
  const win = new JournalWindow(at(0), async ({cx}) => {
    calls.push(cx);
    return {ok: true, data: {revision: cx === 2 ? 0 : 1, cells: [stale]}};
  }, (c, cells) => world.replaceWindow(c, cells));
  win.update(at(1), 0);
  win.update(at(2), 1);
  win.update(at(2), 2);
  assert.deepEqual(win.acceptBatch(event), []);
  await Promise.resolve();
  assert.deepEqual(win.acceptBatch(event), []); // duplicate after entering the window
  assert.equal(world.hasTreeAt(100, 0), false);
  assert.deepEqual(world.damagedCells(), []);
  win.update(at(15), 3);
  await Promise.resolve();
  assert.deepEqual(win.acceptBatch(event), []);
  assert.deepEqual(calls, [2, 15]);
  assert.equal(world.hasTreeAt(100, 0), new ChunkWorld(1).hasTreeAt(100, 0));
});

test('refresh after subscribing, retry errors, ignore late responses after shutdown', async () => {
  let calls = 0, writes = 0;
  const p = {x: 272, y: 272};
  const win = new JournalWindow(p, async () => ++calls === 1
    ? {ok: false, code: 'unknown', status: 0, message: ''}
    : {ok: true, data: {revision: 0, cells: []}}, () => writes++);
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

const origin = {x:0,y:0};
const build = {x:1,y:0,revision:1,layers:{roof:'roof-tile'}};
const collapse = {x:1,y:0,revision:2,layers:{roof:null,rubble:'1'}};
const cleared = {x:1,y:0,revision:3,layers:{rubble:null}};

test('a late HTTP reply cannot reinstall a roof or resurrect a looted pile', () => {
  const world = new ChunkWorld(1);
  const win = new JournalWindow(origin, async () => assert.fail('unexpected resync'), () => {});
  for (const event of [build,collapse,build,cleared,collapse,cleared]) {
    world.loadCells(win.acceptBatch(event));
  }
  assert.equal(world.roofAt(1,0), null);
  assert.equal(world.rubbleAt(1,0), null);
  win.update(origin,0);
});

test('snapshot discards older buffered changes and keeps newer batches intact', async () => {
  const world = new ChunkWorld(1);
  const win = new JournalWindow(origin, async () => ({ok:true,data:{revision:3,cells:[
    {x:1,y:0,layers:{roof:null,rubble:null,feature:'workbench'}},
  ]}}), (center,cells) => world.replaceWindow(center,cells), 1);
  win.reconnect();
  win.update(origin,0);
  win.acceptBatch(collapse);
  await Promise.resolve();
  assert.equal(world.rubbleAt(1,0),null);
  assert.equal(world.featureAt(1,0),'workbench');
  win.reconnect();
  win.update(origin,1);
  const next = {...build,revision:4};
  const extra = [{x:2,y:0,layers:{roof:'roof-tile'}}];
  assert.equal(win.acceptBatch(next,extra).length,2);
  assert.equal(win.acceptBatch(next,extra).length,0);
  await Promise.resolve();
  for (const x of [1,2]) assert.equal(world.roofAt(x,0),'roof-tile');
});

test('revision gap triggers recovery without moving, even during an older snapshot', async () => {
  let reads=0;
  const win = new JournalWindow(origin,async () => ({ok:true,data:{revision:++reads===1?1:3,cells:[]}}),()=>{});
  win.reconnect();
  win.update(origin,0);
  assert.deepEqual(win.acceptBatch(cleared),[]);
  await Promise.resolve();
  win.update(origin,1);
  await Promise.resolve();
  assert.equal(reads,2);
  assert.deepEqual(win.acceptBatch(collapse),[]);
  assert.equal(win.acceptBatch({...build,revision:4}).length,1);
  win.update(origin,2);
  assert.equal(reads,2);
});

test('out-of-window changes advance the clock and stale snapshots cannot roll it back', async () => {
  let reads=0, writes=0;
  const win = new JournalWindow(origin, async () => ({ok:true,data:{revision:++reads===1?0:2,cells:[]}}),()=>{writes++;});
  assert.deepEqual(win.acceptBatch({...build,x:300}),[]);
  assert.equal(win.acceptBatch(collapse).length,1);
  win.update(origin,0);
  assert.equal(reads,0);
  win.reconnect();
  win.update(origin,10);
  await Promise.resolve();
  assert.equal(writes,0);
  win.update(origin,2100);
  await Promise.resolve();
  assert.equal(writes,1);
  assert.equal(win.acceptBatch(cleared).length,1);
});
