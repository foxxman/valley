import assert from 'node:assert/strict';
import test from 'node:test';
import { overlapCenter } from '../src/game/map/position';
import { confirmActionPosition } from '../src/game/net/actionPosition';
import { clearPlacementPath, placementCells } from '../src/game/placement/rules';
import { ChunkWorld } from '../src/game/world/chunkWorld';

test('walls and closed doors block all placement previews, including the roof', () => {
  const world = new ChunkWorld(1);
  world.applyCell({x:10,y:8,layers:{terrain:'grass',tree:null,flora:null}});
  const player = {x:272,y:272};
  for (const blocker of ['wood-wall','wood-wall-v','wood-door','wood-door-v','wood-door-open','wood-door-v-open']) {
    world.applyCell({x:9,y:8,layers:{feature:blocker}});
    for (const kind of ['chest','workbench','wood-post','wood-floor','wood-wall','roof-tile']) {
      assert.equal(placementCells(world, player, [], 32,kind)[14].free,blocker.endsWith('-open'),blocker+' '+kind);
    }
  }
});

test('crossing a corner requires at least one unblocked side, in either direction', () => {
  for (const sx of [-1,1]) for (const sy of [-1,1]) {
    const world = new ChunkWorld(1);
    const at = (dx:number,dy:number) => ({x:-16+sx*dx, y:-1+sy*dy});
    const set = (dx:number,dy:number,feature:string|null) => world.applyCell({...at(dx,dy),layers:{feature}});
    const check = (dx:number,dy:number,clear:boolean) => {
      const {x,y} = at(dx,dy);
      assert.equal(clearPlacementPath(world,-16,-1,x,y),clear);
      assert.equal(clearPlacementPath(world,x,y,-16,-1),clear);
    };
    set(1,0,'wood-wall');
    check(2,1,false);
    check(1,1,true);
    set(0,1,'wood-door');
    check(1,1,false);
    check(2,2,false);
    set(0,1,'wood-door-open');
    check(1,1,true);
    set(1,1,'wood-wall-v');
    check(1,1,true);
    check(2,2,false);
  }
});

test('world interactions wait for position ack, then cancel on tile change or disconnect', async () => {
  for (const [x,ok,status] of [[-0.5,true,'confirmed'],[0,true,'moved'],[-1,false,'unavailable']] as const) {
    const player = {x:-1,y:64};
    let finish!: (ok:boolean)=>void;
    const channel = {syncPosition: (px:number,py:number) => {
      assert.deepEqual([px,py],[-1,64]);
      return new Promise<boolean>(resolve => { finish=resolve; });
    }};
    let done = false;
    const pending = confirmActionPosition(channel,player,32).then(result => {done=true;return result;});
    await Promise.resolve();
    assert.equal(done,false);
    player.x = x;
    finish(ok);
    assert.equal(await pending,status);
  }
});

test('a closing doorway preserves the entry side, including hitbox-only overlap', () => {
  const free = (x: number, y: number) => x !== 0 && y === 0;
  for (const x of [-1, 1]) {
    const from = {x:x * 32 + 16, y:16};
    assert.deepEqual(overlapCenter({x:16,y:16}, from,32,free),from);
    const clipped = {x:x < 0 ? -1 : 33,y:16};
    assert.deepEqual(overlapCenter(clipped,{x:16,y:16},32,free),from);
  }
});
