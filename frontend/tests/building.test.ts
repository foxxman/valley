import test from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { buildingTextures, buildingUrl } from '../src/game/assets';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { actionTarget, dismantleTarget } from '../src/game/world/gatherTarget';
import { buildingFrame, isPlaceable, wallMask } from '../src/game/world/features';
import { placementCells } from '../src/game/placement/rules';

test('all wall masks, floor variants and door states resolve to game textures', () => {
  const keys = new Set<string>();
  for (let mask = 0; mask < 16; mask++) {
    const read = (x: number, y: number) => {
      const bit = y < 0 ? 1 : x > 0 ? 2 : y > 0 ? 4 : 8;
      return mask & bit ? 'wood-wall-v' : null;
    };
    assert.equal(wallMask(read, 0, 0), mask);
    keys.add(buildingFrame('wood-wall', mask));
  }
  keys.add(buildingFrame('wood-wall-v'));
  for (const suffix of ['', '-v']) {
    for (let i = 0; i < 4; i++) keys.add(buildingFrame('wood-floor' + suffix, 0, i));
    for (const state of ['', '-open']) keys.add(buildingFrame('wood-door' + suffix + state));
  }
  assert.deepEqual(keys, new Set(buildingTextures));
  for (const key of keys) assert.ok(existsSync('public' + buildingUrl(key)), key);
  assert.equal(isPlaceable('wood-roof'), false);
});

test('doors connect on their own axis and change collision without losing floor', () => {
  const world = new ChunkWorld(1);
  const feature = world.featureAt.bind(world);
  const target = () => actionTarget(() => null, () => false, () => 'grass', 8, 8, {x: 1, y: 0}, feature);
  world.applyCell({x:9, y:8, layers:{feature:'wood-wall'}});
  assert.equal(target(), null);
  assert.equal(world.isWalkableAt(9,8), false);
  world.applyCell({x:9, y:8, layers:{feature:'wood-door-v', floor:'wood-floor'}});
  assert.equal(target()?.action, 'door');
  assert.equal(world.isWalkableAt(9,8), false);
  world.applyCell({x:9, y:8, layers:{feature:'wood-door-v-open'}});
  assert.equal(wallMask(feature, 9, 7), 4);
  assert.equal(wallMask(feature, 8, 8), 0);
  assert.equal(world.isWalkableAt(9,8), true);
  assert.equal(world.floorAt(9,8), 'wood-floor');
  assert.equal(target()?.kind, 'wood-door-v-open');
});

test('placement distinguishes floor, furnishings and door supports', () => {
  const world = new ChunkWorld(1);
  const read = (kind: string) => placementCells(world, {x:272,y:272}, [], 32, kind);
  assert.equal(read('wood-floor')[12].free, true);
  assert.equal(read('wood-wall')[12].free, false);
  world.applyCell({x:9,y:8,layers:{feature:'workbench'}});
  assert.equal(read('wood-floor')[13].free, true);
  world.applyCell({x:9,y:8,layers:{floor:'wood-floor'}});
  assert.equal(read('wood-floor-v')[13].free, false);
  assert.equal(read('wood-door')[17].free, false);
  for (const x of [7,9]) world.applyCell({x,y:9,layers:{feature:'wood-wall'}});
  assert.equal(read('wood-door')[17].free, true);
  assert.equal(read('wood-door-v')[17].free, false);
});

test('journal refresh invalidates adjacent wall across negative chunk boundary', () => {
  const world = new ChunkWorld(1);
  world.ensureChunk(-1,0);
  world.ensureChunk(0,0);
  const dirty = world.replaceWindow({cx:0,cy:0}, [{x:0,y:5,layers:{feature:'wood-wall'}}]);
  assert.equal(dirty.length, 2);
  assert.equal(wallMask(world.featureAt.bind(world), -1,5), 2);
});

test('taking down a vertical wall clears collision and updates adjacent joints', () => {
  const world = new ChunkWorld(1);
  const read = world.featureAt.bind(world);
  world.applyCell({x:9, y:8, layers:{feature:'wood-wall-v', floor:'wood-floor'}});
  const target = dismantleTarget(9, 8, read(9,8), world.floorAt(9,8));
  assert.deepEqual(target, {action:'strike', x:9, y:8, kind:'wood-wall-v'});
  assert.equal(wallMask(read, 9, 7), 4);
  world.applyCell({x:9, y:8, layers:{feature:null}});
  assert.equal(wallMask(read, 9, 7), 0);
  assert.equal(world.floorAt(9,8), 'wood-floor');
  assert.equal(world.isWalkableAt(9,8), true);
});

test('a wall on cleared ground shows remaining durability until the last strike', () => {
  const world = new ChunkWorld(1);
  world.applyCell({x:13,y:7,layers:{tree:null, durability:null, feature:'wood-wall-v'}});
  world.applyCell({x:13,y:7,layers:{durability:'9'}});
  assert.deepEqual(world.damagedCells(), [{x:13,y:7,remaining:9,max:10}]);
  world.applyCell({x:13,y:7,layers:{feature:null,durability:null}});
  assert.deepEqual(world.damagedCells(), []);
});

test('X hits the exposed layer, E only interacts, floor wear survives the overlay', () => {
  const world = new ChunkWorld(1);
  const feature = world.featureAt.bind(world);
  const use = () => actionTarget(() => null, () => false, () => 'grass', 8, 8, {x:1,y:0}, feature);
  const hit = () => dismantleTarget(9,8,feature(9,8),world.floorAt(9,8));
  world.applyCell({x:9,y:8,layers:{tree:null,floor:'wood-floor-v',floor_durability:'7'}});
  assert.equal(use(),null);
  assert.equal(hit()?.kind,'wood-floor-v');
  for (const kind of ['workbench','chest','wood-door','wood-door-v-open','wood-wall']) {
    world.applyCell({x:9,y:8,layers:{feature:kind,durability:null}});
    assert.deepEqual(world.damagedCells(),[]);
    assert.equal(hit()?.kind,kind);
    assert.equal(use()?.action,kind.startsWith('wood-door') ? 'door' : kind === 'wood-wall' ? undefined : 'open');
    world.applyCell({x:9,y:8,layers:{durability:'4'}});
    assert.deepEqual(world.damagedCells(),[{x:9,y:8,remaining:4,max:10}]);
    world.applyCell({x:9,y:8,layers:{feature:null,durability:null}});
    assert.equal(hit()?.kind,'wood-floor-v');
    assert.deepEqual(world.damagedCells(),[{x:9,y:8,remaining:7,max:10}]);
  }
  world.applyCell({x:9,y:8,layers:{floor:null,floor_durability:null}});
  assert.equal(hit(),null);
});

test('posts block movement, rubble takes E priority, only bare ground accepts a post', () => {
  const world = new ChunkWorld(1);
  const read = (kind: string) => placementCells(world, {x:272,y:272}, [], 32, kind);
  const use = () => actionTarget(() => null, () => false, () => 'grass', 8,8,{x:1,y:0},
    world.featureAt.bind(world), world.rubbleAt.bind(world));
  assert.equal(read('roof-tile')[12].free,true);
  assert.equal(read('wood-post')[13].free,true);
  world.applyCell({x:9,y:8,layers:{feature:'wood-post',roof:'roof-tile'}});
  assert.equal(world.isWalkableAt(9,8),false);
  assert.equal(dismantleTarget(9,8,world.featureAt(9,8),null)?.kind,'wood-post');
  world.applyCell({x:9,y:8,layers:{feature:null,roof:null,rubble:'49'}});
  assert.equal(world.isWalkableAt(9,8),true);
  assert.equal(read('wood-post')[13].free,false);
  assert.deepEqual(use(),{action:'loot',x:9,y:8,kind:'rubble'});
  world.applyCell({x:9,y:8,layers:{rubble:null}});
  assert.equal(use(),null);
  assert.equal(read('wood-post')[13].free,true);
});

test('rubble blocks use and dismantling until the last tile is picked up', () => {
  for (const feature of ['workbench','chest','wood-post',null]) {
    assert.equal(dismantleTarget(9,8,feature,'wood-floor','1'),null);
    assert.equal(dismantleTarget(9,8,feature,'wood-floor',null)?.kind,feature ?? 'wood-floor');
  }
});

test('clearing the chest ahead makes it usable even while standing on another pile', () => {
  const world = new ChunkWorld(1);
  const use = () => actionTarget(() => null, () => false, () => 'grass', 8,8,{x:1,y:0},
    world.featureAt.bind(world), world.rubbleAt.bind(world));
  world.applyCell({x:8,y:8,layers:{rubble:'1'}});
  world.applyCell({x:9,y:8,layers:{rubble:'1',feature:'chest'}});
  assert.equal(use()?.action,'loot');
  world.applyCell({x:9,y:8,layers:{rubble:null}});
  assert.equal(use()?.action,'open');
});

test('piles shield each buried layer from E, X and new placement, even after a partial pickup', () => {
  for (const feature of ['chest','workbench','wood-post',null]) {
    const world = new ChunkWorld(1);
    const target = () => actionTarget(() => null, () => false, () => 'grass', 8,8,{x:1,y:0},
      world.featureAt.bind(world), world.rubbleAt.bind(world));
    world.applyCell({x:9,y:8,layers:{feature,roof:null,rubble:'2'}});
    for (const count of ['2','1']) {
      world.applyCell({x:9,y:8,layers:{rubble:count}});
      assert.deepEqual(target(),{action:'loot',kind:'rubble',x:9,y:8});
      assert.equal(dismantleTarget(9,8,feature,null,world.rubbleAt(9,8)),null);
      for (const kind of ['wood-floor','wood-post','wood-wall','workbench','chest']) {
        assert.equal(placementCells(world,{x:272,y:272},[],32,kind)[13].free,false,kind);
      }
    }
    world.applyCell({x:9,y:8,layers:{rubble:null}});
    assert.equal(world.featureAt(9,8),feature);
    assert.equal(target()?.action,feature==='chest'||feature==='workbench'?'open':undefined);
    assert.equal(placementCells(world,{x:272,y:272},[],32,'wood-floor')[13].free,true);
  }
});
