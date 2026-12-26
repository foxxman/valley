import test from 'node:test';
import assert from 'node:assert/strict';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { moveIndex, placementCells } from '../src/game/placement/rules';

test('arrows stay in the inventory and placement grid, including edges', () => {
  assert.equal(moveIndex(4, 'ArrowRight', 20, 5), 4);
  assert.equal(moveIndex(5, 'ArrowLeft', 20, 5), 5);
  assert.equal(moveIndex(1, 'ArrowUp', 20, 5), 1);
  assert.equal(moveIndex(19, 'ArrowDown', 20, 5), 19);
  assert.equal(moveIndex(19, 'ArrowDown', 25, 5), 24);
  assert.equal(moveIndex(24, 'ArrowUp', 25, 5), 19);
});

test('square includes corners, excludes players, resources and persisted chests', () => {
  const world = new ChunkWorld(1);
  const read = () => placementCells(world, {x: 272, y: 272}, [{x: 240, y: 272}], 32);
  const cells = read();
  assert.equal(cells.length, 25);
  assert.deepEqual(cells[24], {x: 10, y: 10, free: true});
  assert.equal(cells[11].free, false);
  assert.equal(cells[12].free, false);
  assert.equal(cells[14].free, false);
  world.applyCell({x: 10, y: 8, layers: {flora: null}});
  assert.equal(read()[14].free, true);
  world.applyCell({x: 10, y: 8, layers: {feature: 'chest'}});
  world.releaseFarChunks(300, 300, 1);
  assert.equal(read()[14].free, false);
  assert.equal(world.featureAt(10, 8), 'chest');
  assert.equal(world.isWalkableAt(10, 8), false);
});

test('negative coordinates and blocked terrain across the origin', () => {
  const world = new ChunkWorld(1);
  const read = () => placementCells(world, {x: -16, y: -16}, [], 32);
  assert.deepEqual(read()[12], {x: -1, y: -1, free: false});
  for (const terrain of ['stone', 'water', 'grass', 'stone-shards']) {
    world.applyCell({x: 0, y: 0, layers: {terrain, tree: null, flora: null}});
    assert.equal(read()[18].free, terrain === 'grass' || terrain === 'stone-shards');
  }
  world.applyCell({x: 0, y: 0, layers: {tree: 'present'}});
  assert.equal(read()[18].free, false);
});

test('placement permits movement but suppresses world actions, menus still pause movement', async () => {
  const {movementMode, isPlayPaused} = await import('../src/game/ui/pause');
  const flags = new Set<string>();
  const registry = {get: (key: string) => flags.has(key)};
  assert.equal(movementMode(registry), 'normal');
  flags.add('placing');
  assert.equal(movementMode(registry), 'placing');
  assert.equal(isPlayPaused(registry), true);
  flags.add('inventoryOpen');
  assert.equal(movementMode(registry), 'paused');
});

test('walking shifts placement at tile boundaries and recalculates hitbox even within one tile', () => {
  const world = new ChunkWorld(1);
  for (let x = -3; x <= 4; x++) world.applyCell({x,y:0,layers:{terrain:'grass',tree:null,flora:null}});
  const read = (x: number) => placementCells(world, {x,y:16}, [], 32, 'wood-wall');
  assert.deepEqual(read(-1)[13], {x:0,y:0,free:false});
  assert.deepEqual(read(16)[13], {x:1,y:0,free:true});
  assert.deepEqual(read(31)[13], {x:1,y:0,free:false});
  assert.deepEqual(read(32)[13], {x:2,y:0,free:true});
  assert.deepEqual(read(32)[11], {x:0,y:0,free:false});
  assert.deepEqual(read(48)[11], {x:0,y:0,free:true});
});
