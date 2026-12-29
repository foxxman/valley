import test from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { yardAction, yardFrame, yardFrames, yardStatus, readBatch, type Batch } from '../src/game/world/yard';
import { blocksMovement, isPlaceable } from '../src/game/world/features';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { placementCells } from '../src/game/placement/rules';
import { worldKeys } from '../src/game/ui/worldKeys';
import { itemIconUrl } from '../src/game/inventory/icons';

const b:Batch={kind:'drying-rack',count:20,done:0,hits:0,due:240000,x:7,y:7};
test('drying follows active time and the batch survives journal reload',()=>{
  const w=new ChunkWorld(1);
  w.applyCell({x:7,y:7,layers:{feature:b.kind,batch:JSON.stringify(b)}});
  assert.deepEqual(w.batchAt(7,7),b);
  assert.equal(yardAction(b,b.due-1,''),'yard-wait');
  assert.equal(yardAction(b,b.due,''),'yard-take');
  assert.equal(yardFrame(b,0),'drying-rack-fresh3');
  assert.equal(yardFrame(b,b.due),'drying-rack-dry3');
  assert.match(yardStatus(b,0),/4:00/);
  assert.equal(readBatch('bad'),null);
  assert.equal(readBatch(JSON.stringify({...b,hits:3})),null);
  w.applyCell({x:7,y:7,layers:{feature:null,batch:null}});
  assert.equal(w.batchAt(7,7),null);
});

test('flail hits precede picking up completed sheaves until the last hit',()=>{
  const mill:Batch={...b,kind:'threshing-floor',due:0,count:2,hits:1,done:3};
  assert.equal(yardAction(mill,0,'flail'),'yard-hit');
  assert.equal(yardAction(mill,0,''),'yard-take');
  assert.match(yardStatus(mill,0),/15.*6/);
  assert.equal(yardAction({...mill,count:0,hits:0},0,'flail'),'yard-take');
  assert.equal(yardAction({...mill,count:0,hits:0,done:0},0,'flail'),'yard-load');
  for(const key of yardFrames) assert.ok(existsSync('public/assets/items/'+key+'.png'),key);
  for(const key of ['dry-sheaf','straw','straw-bale','drying-rack','threshing-floor']) assert.ok(existsSync('public'+itemIconUrl(key)));
  for(const key of ['wheat-sheaf','straw-bale','drying-rack','threshing-floor']) assert.ok(isPlaceable(key));
  assert.ok(!blocksMovement('threshing-floor'));
  for(const key of ['straw-bale','drying-rack','stook']) assert.ok(blocksMovement(key));
});

test('placement validates every occupied tile, floors, stubble and footprint bounds',()=>{
  const w=new ChunkWorld(1,16,3);
  w.ensureChunk(0,0);
  const free=(slug:string,x=7,y=7)=>placementCells(w,{x:272,y:272},[],32,slug).find(c=>c.x===x&&c.y===y)!.free;
  assert.ok(free('drying-rack'));
  assert.ok(!free('drying-rack',7,8));
  assert.ok(!free('drying-rack',10,7));
  w.applyCell({x:7,y:7,layers:{flora:'stubble'}});
  assert.ok(free('wheat-sheaf'));
  assert.ok(!free('drying-rack'));
  for(const [x,y] of [[7,7],[7,8],[8,7],[8,8]]){
    assert.ok(!free('threshing-floor'));
    w.applyCell({x,y,layers:{floor:'wood-floor-v',flora:null}});
  }
  assert.ok(free('threshing-floor'));
  w.applyCell({x:8,y:8,layers:{feature:'chest'}});
  assert.ok(!free('threshing-floor'));
});
test('physical H and G ignore repeat and paused guide',()=>{
  let paused=false;
  const keys=worldKeys({get:()=>paused},{onToggleInventory(){},onToggleCraft(){}});
  for(const [code,action] of [['KeyH','hand-thresh'],['KeyG','collect']]){
    paused=false;
    keys.keydown({code,key:'р'} as KeyboardEvent);
    assert.equal(keys.takeAction(),action);
    keys.keydown({code,repeat:true} as KeyboardEvent);
    assert.equal(keys.takeAction(),undefined);
    paused=true;
    keys.keydown({code} as KeyboardEvent);
    assert.equal(keys.takeAction(),undefined);
  }
});
