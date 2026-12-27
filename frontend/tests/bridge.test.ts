import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { swimStateAt } from '../src/game/entities/swim';
import { buildingUrl } from '../src/game/assets';
import { bridgeFrames, bridgeMask, bridgePlan, openWater, railBlocks } from '../src/game/world/bridge';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { placementCells } from '../src/game/placement/rules';
import { isPlaceable } from '../src/game/world/features';
import { dismantleTarget } from '../src/game/world/gatherTarget';

const x = -32, y = 57;
const deck = 'wood-bridge', post = 'bridge-post';
const directions = [[0,-1],[1,0],[0,1],[-1,0]];

test('all straight, corner, junction and end masks match the rails on both sides', () => {
  assert.equal(new Set(bridgeFrames).size, 33);
  for (const frame of bridgeFrames) {
    const png = readFileSync('public' + buildingUrl(frame));
    assert.equal(png.readUInt32BE(16), 32);
    assert.equal(png.readUInt32BE(20), 32);
  }
  const w = new ChunkWorld(1,16,3);
  w.applyCell({x,y,layers:{floor:deck,feature:post}});
  for (let mask=0;mask<16;mask++) {
    directions.forEach(([dx,dy],i) => {
      const connected = !!(mask & (1<<i));
      w.applyCell({x:x+dx,y:y+dy,layers:{floor: connected ? deck : null}});
      assert.equal(railBlocks(w,x,y,x+dx,y+dy), !connected);
      assert.equal(railBlocks(w,x+dx,y+dy,x,y), !connected);
    });
    assert.equal(bridgeMask(w,x,y),mask);
  }
});

test('shore entry, swimming and exposed pile after a collapse', () => {
  const w = new ChunkWorld(1,16,3);
  w.applyCell({x:x-1,y,layers:{terrain:'grass'}});
  w.applyCell({x:x+2,y,layers:{terrain:'grass'}});
  assert.deepEqual(bridgePlan(w,x,y,false),[{x,y},{x:x+1,y}]);
  assert.deepEqual(bridgePlan(w,x,y,true),[]);
  w.applyCell({x,y,layers:{floor:deck}});
  assert.equal(openWater(w,x,y),false);
  assert.deepEqual(swimStateAt(w,x*32,y*32,32),{inWater:false,clipBottom:false});
  assert.equal(railBlocks(w,x-1,y,x,y),false);
  assert.equal(railBlocks(w,x,y,x+1,y+1),true);
  assert.equal(bridgeMask(w,x,y),8);
  assert.equal(dismantleTarget(x,y,null,deck)?.kind,deck);
  assert.equal(dismantleTarget(x,y,post,deck)?.kind,post);
  w.applyCell({x,y,layers:{feature:post,floor:null}});
  assert.equal(openWater(w,x,y),true);
  assert.ok(swimStateAt(w,x*32,y*32,32).inWater);
  assert.equal(railBlocks(w,x,y,x+1,y),false);
  assert.equal(w.isWalkableAt(x,y),true);
});

test('spans require two supports, refresh across chunks, and cannot form a 2x2 platform', () => {
  const w = new ChunkWorld(1,16,3);
  assert.ok(isPlaceable(deck));
  assert.ok(!isPlaceable(post));
  const read = (kind:string) => placementCells(w,{x:(x+.5)*32,y:(y+1.5)*32},[],32,kind)[7];
  assert.equal(read('wood-post').free,true);
  assert.equal(read(deck).free,false);
  w.applyCell({x:x-1,y,layers:{feature:post}});
  w.applyCell({x:x+3,y,layers:{feature:post}});
  assert.equal(read(deck).free,false);
  w.applyCell({x:x+2,y,layers:{feature:post}});
  assert.equal(read(deck).free,true);
  assert.equal(read(deck).span?.length,2);
  assert.equal(read(deck+'-v').free,false);
  w.applyCell({x,y:y+1,layers:{floor:deck}});
  w.applyCell({x:x+1,y:y+1,layers:{floor:deck}});
  assert.equal(read(deck).free,false);
  w.applyCell({x,y:y+1,layers:{floor:null}});
  w.applyCell({x:x-1,y,layers:{feature:null}});
  assert.equal(read(deck).free,false);
  w.applyCell({x,y,layers:{feature:post}});
  assert.equal(read(deck).span?.length,1);
  assert.equal(read('wood-post').free,false);
});
