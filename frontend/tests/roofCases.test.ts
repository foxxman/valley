import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { planRoof, cellKey, roofConfirmation } from '../src/game/roof/plan';
import { revealedRoom } from '../src/game/roof/visibility';
import { RoofRemoval } from '../src/game/roof/removal';
import { JournalWindow } from '../src/game/map/window';
import type { MapCell } from '../src/game/map/types';

const cases = JSON.parse(readFileSync('../backend/internal/mapstate/testdata/rooms.json', 'utf8'));
const kinds: Record<string, string> = {
  '#': 'wood-wall', D: 'wood-door', O: 'wood-door-v-open', P: 'wood-post', C: 'chest', B: 'workbench',
};

for (const plan of cases) {
  test('roof preview matches server plan: ' + plan.name, () => {
    const world = new ChunkWorld(1);
    let start = {x: 0, y: 0};
    plan.rows.forEach((row: string, j: number) => Array.from(row).forEach((ch, i) => {
      const x = i - 17, y = j - 2;
      if (ch === '@') start = {x, y};
      if (kinds[ch]) world.applyCell({x, y, layers: {feature: kinds[ch]}});
      if (ch === 'R') world.applyCell({x, y, layers: {roof: 'roof-tile'}});
    }));
    const result = planRoof(world, start.x, start.y);
    assert.equal(result.error, plan.error ?? null);
    if (result.error === 'roof_unsupported') assert.deepEqual(result.unsupported, [{x:-13,y:2}]);
    if (plan.error) return;
    assert.equal(result.cells.length, plan.area);
    for (const cell of result.cells) world.applyCell({...cell, layers: {roof:'roof-tile'}});
    const keys = new Set(result.cells.map(c => cellKey(c.x, c.y)));
    assert.equal(keys.size, plan.area);
    assert.deepEqual(revealedRoom(world, start), keys);
    assert.equal(planRoof(world, start.x, start.y).error, 'roof_covered');
  });
}

test('R cancels on release one millisecond early, modal, lost roof or a change of tile', () => {
  const here = {x:-16,y:0};
  for (const cancel of [{down:false, tile:here}, {down:true, tile:null}, {down:true, tile:{x:-16,y:1}}]) {
    const hold = new RoofRemoval();
    hold.update(0,true,here);
    assert.equal(hold.update(1499,true,here),1499/1500);
    assert.equal(hold.update(1500,cancel.down,cancel.tile),0);
    assert.equal(hold.update(1501,true,here),0);
    assert.equal(hold.update(1800,false,here),0);
    assert.equal(hold.update(2000,true,here),0);
    assert.equal(hold.update(3600,true,here),1);
    assert.equal(hold.update(5100,true,here),0);
  }
});

test('late snapshot cannot restore a collapsed roof or a looted pile across a chunk seam', async () => {
  const world = new ChunkWorld(1);
  const original: MapCell[] = [-17,-16].map(x => ({
    x,y:-1,layers:{feature:x===-17?'chest':'workbench',roof:'roof-tile',floor:'wood-floor',floor_durability:'4'},
  }));
  world.loadCells(original);
  const spawn = {x:-512,y:-32};
  const journal = new JournalWindow(spawn, async () => ({ok:true,data:{revision:0,cells:original}}),
    (center,cells) => {world.replaceWindow(center,cells);});
  journal.reconnect();
  journal.update(spawn,0);
  const collapse = original.map(({x,y}) => ({x,y,layers:{roof:null,rubble:'1'}}));
  // HTTP and socket may deliver the same committed patch twice.
  const first = {...collapse[0],revision:1};
  assert.equal(journal.acceptBatch(first,collapse.slice(1)).length,2);
  assert.deepEqual(journal.acceptBatch(first,collapse.slice(1)),[]);
  assert.equal(journal.acceptBatch({x:-17,y:-1,layers:{rubble:null},revision:2}).length,1);
  await Promise.resolve();
  assert.equal(world.roofAt(-17,-1),null);
  assert.equal(world.roofAt(-16,-1),null);
  assert.equal(world.rubbleAt(-17,-1),null);
  assert.equal(world.rubbleAt(-16,-1),'1');
  assert.equal(world.featureAt(-17,-1),'chest');
  assert.equal(world.featureAt(-16,-1),'workbench');
  assert.equal(world.floorAt(-17,-1),'wood-floor');
  journal.close();
});

test('roof confirmation is translation and order independent, including signed chunk seams', () => {
  const origin = {x:-1234,y:42};
  const cells = [{x:-1234,y:43},origin,{x:-1235,y:42},{x:-1234,y:41}];
  assert.equal(roofConfirmation(origin,cells),'-1,0;0,-1;0,0;0,1');
  assert.equal(cells[0].y,43);
  const maximum = Array.from({length:256}, (_,i) => ({x:i%16-15,y:Math.floor(i/16)-15}));
  const plan = roofConfirmation({x:0,y:0},maximum);
  assert.equal(plan.split(';').length,256);
  assert.ok(JSON.stringify({x:0,y:0,slot:0,kind:'roof-tile',roofPlan:plan}).length < 4096);
});

test('removal hold cancels on a different room outline even at the same tile count', () => {
  const hold = new RoofRemoval();
  const here = {x:8,y:8};
  hold.update(0,true,here,'0,0;0,1');
  assert.equal(hold.update(1500,true,here,'0,0;1,0'),0);
  assert.equal(hold.update(3000,true,here,'0,0;1,0'),0);
  hold.update(3100,false,here);
  hold.update(3200,true,here,'0,0;1,0');
  assert.equal(hold.update(4700,true,here,'0,0;1,0'),1);
});
