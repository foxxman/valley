import test from 'node:test';
import assert from 'node:assert/strict';
import { visibleRecipes } from '../src/game/craft/availability';
import { itemIconUrl } from '../src/game/inventory/icons';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { isPlaceable } from '../src/game/world/features';
import { actionTarget } from '../src/game/world/gatherTarget';
import { nearbyChests } from '../src/game/storage/rules';

test('workbench includes basic recipes and only its own station recipes', () => {
  const result = {slug: 'test', name: 'Test', quantity: 1, maxStack: 1, iconKey: 'test'};
  const basic = {slug: 'workbench', result, ingredients: []};
  const special = {...basic, slug: 'special', requiredStation: 'workbench'};
  const all = [basic, special, {...basic, requiredStation: 'other'}];
  assert.deepEqual(visibleRecipes(all, false), [basic]);
  assert.deepEqual(visibleRecipes(all, true), [basic, special]);
});

test('a placed workbench blocks movement and targets crafting, never chest storage', () => {
  assert.equal(isPlaceable('workbench'), true);
  assert.equal(isPlaceable('wood'), false);
  assert.equal(itemIconUrl('workbench'), '/assets/items/workbench.png');
  const world = new ChunkWorld(1);
  world.applyCell({x: 9, y: 8, layers: {feature: 'workbench'}});
  world.releaseFarChunks(300, 300, 1);
  assert.equal(world.isWalkableAt(9, 8), false);
  const feature = world.featureAt.bind(world);
  assert.deepEqual(nearbyChests(8, 8, feature), []);
  assert.deepEqual(actionTarget(() => 'flower-0', () => false, () => 'grass', 8, 8, {x:1, y:0}, feature),
    {action:'open', x:9, y:8, kind:'workbench'});
});
