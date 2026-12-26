import { RoofRemoval } from '../src/game/roof/removal';
import type Phaser from 'phaser';
import test from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { cellKey, planRoof } from '../src/game/roof/plan';
import { roofFrame, roofFrames } from '../src/game/roof/tiles';
import { currentRoom, exteriorEntrances, revealedRoom, roofSurface } from '../src/game/roof/visibility';
import { RoofLayer } from '../src/game/roof/RoofLayer';

function room(width: number, height: number, left = 0, top = 0) {
  const world = new ChunkWorld(1);
  for (let y = -1; y <= height; y++) {
    for (let x = -1; x <= width; x++) {
      if (x !== -1 && x !== width && y !== -1 && y !== height) continue;
      const feature = x === 0 && y === height ? 'wood-door-open' : 'wood-wall';
      world.applyCell({ x: x + left, y: y + top, layers: { feature } });
    }
  }
  return world;
}

test('preview checks a closed room with a door across negative chunk boundaries, without terrain generation', () => {
  const world = room(6, 5, -2, -17);
  const plan = planRoof(world, -1, -16);
  assert.equal(plan.error, null);
  assert.equal(plan.cells.length, 30);
  assert.equal(world.listChunkCoords().length, 0);
  assert.equal(planRoof(world, -2, -12).error, 'roof_open');
  world.applyCell({ x: -2, y: -12, layers: { feature: 'wood-wall' } });
  assert.equal(planRoof(world, -1, -16).error, 'roof_door');
  world.applyCell({ x: -2, y: -12, layers: { feature: null } });
  assert.equal(planRoof(world, -1, -16).error, 'roof_open');
  assert.equal(planRoof(new ChunkWorld(1), 0, 0).error, 'roof_open');
});

test('support radius counts orthogonal steps, and a post occupies a billed interior tile', () => {
  const world = room(7, 7);
  world.applyCell({ x: 3, y: 3, layers: { feature: 'workbench' } });
  const plan = planRoof(world, 0, 0);
  assert.equal(plan.error, 'roof_unsupported');
  assert.deepEqual(plan.unsupported, [{x: 3, y: 3}]);
  world.applyCell({ x: 1, y: 1, layers: { feature: 'wood-post' } });
  assert.equal(planRoof(world, 1, 1).error, 'roof_unsupported');
  world.applyCell({ x: 1, y: 2, layers: { feature: 'wood-post' } });
  const supported = planRoof(world, 1, 2);
  assert.equal(supported.error, null);
  assert.equal(supported.cells.length, 49);
  world.applyCell({ x: 6, y: 6, layers: { roof: 'roof-tile' } });
  assert.equal(planRoof(world, 1, 2).error, 'roof_covered');
});

test('room dimensions and area have independent limits', () => {
  assert.equal(planRoof(room(45, 1), 1, 0).error, null);
  assert.equal(planRoof(room(46, 1), 0, 0).error, 'roof_large');
  assert.equal(planRoof(room(1, 46), 0, 10).error, 'roof_large');
  assert.equal(planRoof(room(16, 16), 0, 0).cells.length, 256);
  assert.equal(planRoof(room(16, 17), 0, 0).error, 'roof_large');
});

test('only the current room is revealed, switching at either doorway midpoint', () => {
  const world = new ChunkWorld(1);
  for (const [x, y] of [[-2,0], [-1,0], [1,0], [1,2]]) {
    world.applyCell({ x, y, layers: { roof: 'roof-tile' } });
  }
  world.applyCell({x:0, y:0, layers:{feature:'wood-door-v-open'}});
  world.applyCell({x:1, y:1, layers:{feature:'wood-door-open'}});
  world.applyCell({x:-3, y:0, layers:{feature:'wood-door-v-open'}});
  const visible = (x: number, y: number) => revealedRoom(world, currentRoom(world, x, y, 32));
  assert.deepEqual(visible(-108,16), new Set());
  assert.deepEqual(visible(-95,16), new Set(['-2,0','-1,0']));
  assert.deepEqual(visible(15,16), new Set(['-2,0','-1,0']));
  assert.deepEqual(visible(16,16), new Set(['1,0']));
  assert.deepEqual(visible(48,47), new Set(['1,0']));
  assert.deepEqual(visible(48,48), new Set(['1,2']));
  const surface = roofSurface(world.roofCells(), visible(48,47));
  assert.equal(surface.has('0,0'), false);
  assert.equal(surface.has('1,2'), false);
  assert.equal(surface.has('1,3'), true);
  assert.equal(roofSurface(world.roofCells(), new Set()).has('0,0'), true);
});

test('roof masks resolve all 256 neighborhoods into the 47 matching files', () => {
  const around = [[0,-1],[1,0],[0,1],[-1,0],[1,-1],[1,1],[-1,1],[-1,-1]];
  const keys = new Set<string>();
  for (let mask = 0; mask < 256; mask++) {
    const coords = around.flatMap(([x,y], i) => mask & (1 << i) ? [cellKey(x,y)] : []);
    keys.add(roofFrame(new Set(coords), 0, 0));
  }
  assert.equal(keys.size, 47);
  assert.deepEqual(keys, new Set(roofFrames));
  for (const key of keys) assert.ok(existsSync('public/assets/buildings/' + key + '.png'), key);
});

test('roof layer reuses sprites, releases them after collapse and follows journal replacement', () => {
  const world = new ChunkWorld(1);
  const cell = { x:0, y:0, layers:{roof:'roof-tile'} };
  world.loadCells([cell]);
  let images = 0;
  let minY = Infinity;
  const scene = {
    cameras: { main: { width: 800, height: 600 } },
    add: {
      image(_x: number, y: number, key: string) {
        minY = Math.min(minY, y);
        images++;
        return {
          texture: {key}, setOrigin(){return this;}, setDisplaySize(){return this;}, setDepth(){return this;},
          destroy(){images--;},
        };
      },
      graphics() { return {setDepth(){return this;}, clear(){}, fillStyle(){return this;}, fillRect(){}, destroy(){}}; },
    },
  };
  const layer = new RoofLayer(scene as unknown as Phaser.Scene, world, 32);
  layer.update(-48,16);
  assert.equal(images, 6);
  assert.equal(minY, -44);
  assert.equal(layer.hiddenAt(0,0), true);
  assert.equal(layer.confirmationAt(0,0),undefined);
  layer.update(-47,16);
  assert.equal(images, 6);
  layer.update(16,16);
  assert.equal(layer.hiddenAt(0,0), false);
  assert.equal(layer.confirmationAt(0,0),'0,0');
  assert.equal(images, 0);
  layer.update(-48,16);
  assert.equal(images, 6);
  world.applyCell({x:0,y:0,layers:{roof:null,rubble:'5'}});
  layer.invalidate();
  layer.update(-48,16);
  assert.equal(images, 0);
  assert.equal(world.rubbleAt(0,0),'5');
  world.ensureChunk(0,0);
  assert.deepEqual(world.replaceWindow({cx:0,cy:0}, [cell]), [{cx:0,cy:0}]);
  layer.invalidate();
  layer.update(-48,16);
  assert.equal(images, 6);
  assert.equal(world.rubbleAt(0,0), null);
  layer.destroy();
  assert.equal(images, 0);
});

test('only outside doors obscured by roofing get edge markers', () => {
  const world = room(3, 3);
  const doors = [
    { x:1, y:-1, feature:'wood-door' },
    { x:-1, y:1, feature:'wood-door-v-open' },
    { x:3, y:1, feature:'wood-door-v' },
  ];
  for (const {x,y,feature} of doors) world.applyCell({x,y,layers:{feature}});
  for (let x=0; x<3; x++) {
    for (let y=0; y<3; y++) world.applyCell({x,y,layers:{roof:'roof-tile'}});
  }
  const marks = () => exteriorEntrances(world, new Set());
  assert.deepEqual(marks(), [
    {x:-1,y:1,edge:'west',open:true},
    {x:1,y:-1,edge:'north',open:false},
    {x:3,y:1,edge:'east',open:false},
  ]);
  // Enclose the room to the east but leave its roof unfinished.
  for (const [x,y] of [[4,0],[4,2],[5,1]]) world.applyCell({x,y,layers:{feature:'wood-wall'}});
  assert.equal(marks().length, 2);
  world.applyCell({x:4,y:1,layers:{roof:'roof-tile'}});
  assert.equal(marks().length, 2);
  assert.deepEqual(exteriorEntrances(world, revealedRoom(world, {x:0,y:0})), []);
});

test('roof removal needs a fresh hold on the same tile, once per press', () => {
  const hold = new RoofRemoval();
  const tile = {x: 3, y: 4};
  assert.equal(hold.update(0, true, null), 0);
  assert.equal(hold.update(2000, true, tile), 0);
  hold.update(2010, false, tile);
  hold.update(2020, true, tile);
  assert.equal(hold.update(2770, true, tile), 0.5);
  assert.equal(hold.update(3520, true, {x:4, y:4}), 0);
  hold.update(3530, false, tile);
  hold.update(3540, true, tile);
  assert.equal(hold.update(5040, true, tile), 1);
  assert.equal(hold.update(7060, true, tile), 0);
  hold.update(7070, false, tile);
  hold.update(7080, true, tile);
  assert.equal(hold.update(8580, true, null), 0);
});
