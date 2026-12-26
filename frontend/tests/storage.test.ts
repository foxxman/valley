import test from 'node:test';
import assert from 'node:assert/strict';
import { freeCenter } from '../src/game/map/position';
import { actionTarget } from '../src/game/world/gatherTarget';
import { availableSpace, moveStorageSelection, nearbyChests } from '../src/game/storage/rules';
import { placementCells } from '../src/game/placement/rules';
import { ChunkWorld } from '../src/game/world/chunkWorld';

test('open a facing chest before picking a flower, exclude diagonal chests', () => {
  const feature = (x: number, y: number) => x === -1 && y >= 0 ? 'chest' : null;
  assert.deepEqual(nearbyChests(0, 0, feature), [{x: -1, y: 0}]);
  assert.deepEqual(actionTarget(() => 'flower-0', () => false, () => 'grass', 0, 0, {x:-1, y:0}, feature),
    {action:'open', x:-1, y:0, kind:'chest'});
});

test('only compatible partial stacks count in a full chest', () => {
  const item = {id: 'wood', name: 'Wood', description: '', slug: 'wood', iconKey: 'wood', maxStack: 10};
  const slot = {index: 0, quantity: 5, item};
  const slots = [{...slot, quantity: 9}, {...slot, index: 1, item: {...item, id:'stone'}}];
  assert.equal(availableSpace({slots, capacity:2}, slot), 1);
  assert.equal(availableSpace({slots, capacity:3}, slot), 5);
});

test('a chest cannot overlap a player and blocks a saved position', () => {
  const world = new ChunkWorld(1);
  const cells = placementCells(world, {x:287,y:272}, [], 32);
  assert.equal(cells[13].free, false);
  world.applyCell({x:8,y:8,layers:{feature:'chest'}});
  const next = freeCenter({x:272,y:272},32,(x,y) => world.isWalkableAt(x,y));
  assert.ok(next);
  assert.equal(Math.abs(next.x - 272) + Math.abs(next.y - 272),32);
});

test('horizontal arrows cross the inner edge in both directions on every row', () => {
  const views = [{ capacity: 20, slots: [] }, { capacity: 20, slots: [] }];
  for (const first of [0, 5, 10, 15]) {
    const last = first + 4;
    assert.deepEqual(moveStorageSelection(0, last, 'ArrowRight', views), { panel: 1, index: first });
    assert.deepEqual(moveStorageSelection(1, first, 'ArrowLeft', views), { panel: 0, index: last });
    assert.deepEqual(moveStorageSelection(0, first, 'ArrowLeft', views), { panel: 0, index: first });
    assert.deepEqual(moveStorageSelection(1, last, 'ArrowRight', views), { panel: 1, index: last });
  }
  assert.deepEqual(moveStorageSelection(1, 5, 'ArrowRight', views), { panel: 1, index: 6 });
  assert.deepEqual(moveStorageSelection(0, 9, 'ArrowDown', views), { panel: 0, index: 14 });
});
