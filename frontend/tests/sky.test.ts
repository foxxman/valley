import test from 'node:test';
import assert from 'node:assert/strict';
import { lighting, readSky, reaches, type Sky } from '../src/game/visual/sky';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { placementCells } from '../src/game/placement/rules';
import { heldItem } from '../src/game/visual/heldItems';

const sky: Sky = {kind:'clear',previous:'clear',since:0};

test('clock starts at 08:00, advances one minute per second and wraps at midnight', () => {
  for (const [tick,time,day] of [[0,'08:00',1],[1000,'08:01',1],[959999,'23:59',1],
    [960000,'00:00',2],[1440000,'08:00',2]] as const) {
    const l = lighting(tick,sky);
    assert.equal(l.time,time);
    assert.equal(l.day,day);
  }
  assert.equal(lighting(240000,sky).darkness,0);
  assert.ok(lighting(960000,sky).darkness >= .8);
  for (const t of [780000,1260000,1380000]) {
    assert.ok(Math.abs(lighting(t-1,sky).darkness-lighting(t+1,sky).darkness)<.001);
  }
});

test('smooth rain, drying, fog, malformed synchronization', () => {
  const rain:Sky = {kind:'rain',previous:'overcast',since:1000};
  assert.equal(readSky({sky:rain},999),undefined);
  assert.deepEqual(readSky({sky:rain},1000),rain);
  for (const kind of ['__proto__', null, 1, 'snow']) {
    assert.equal(readSky({sky:{...rain,kind}},1000),undefined);
  }
  assert.equal(lighting(1000,rain).rain,0);
  assert.equal(lighting(21000,rain).rain,lighting(41000,rain).rain/2);
  const dry:Sky={kind:'overcast',previous:'rain',since:0};
  assert.equal(lighting(41000,dry).rain,0);
  assert.ok(lighting(41000,dry).wet>0);
  assert.equal(lighting(96000,dry).wet,0);
  assert.equal(lighting(40000,{...sky,kind:'fog'}).fog,1);
});

test('light stops behind obstacles and at sealed diagonal corners in all quadrants', () => {
  for (const a of [-1,1]) for (const b of [-1,1]) {
    const blocked=(x:number,y:number)=>x===a && y===0 || x===0 && y===b;
    assert.equal(reaches(0,0,a,0,blocked),true);
    assert.equal(reaches(0,0,a*4,0,blocked),false);
    assert.equal(reaches(0,0,0,b*4,blocked),false);
    assert.equal(reaches(0,0,a,b,blocked),false);
    assert.equal(reaches(0,0,-a,-b,blocked),true);
  }
});

test('torch layer respects facing, floors, roofs, rubble and persisted overrides', () => {
  assert.equal(heldItem('torch')?.name,'Факел');
  const w = new ChunkWorld(1);
  const free = (y:number) => placementCells(w,{x:304,y:y*32+16},[],32,'torch')
    .find(c=>c.x===9 && c.y===8)!.free;
  const set=(layers:Record<string,string|null>)=>w.applyCell({x:9,y:8,layers});
  set({floor:'wood-floor',roof:'roof-tile'});
  assert.ok(free(8));
  for(const feature of ['wood-post','wood-wall','wood-wall-v']) {
    set({feature});
    assert.ok(free(9));
    assert.ok(!free(7));
  }
  set({feature:null,torch:'torch'});
  assert.ok(!free(9) && w.isWalkableAt(9,8));
  w.releaseFarChunks(200,200,1);
  assert.ok(w.torchAt(9,8));
  set({torch:null,rubble:'1'});
  assert.ok(!free(9));
  set({rubble:null,feature:'wood-door-open'});
  assert.ok(!free(9));
});
