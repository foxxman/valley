import test from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { farmTarget } from '../src/game/world/farm';
import { heldItem } from '../src/game/visual/heldItems';
import { itemIconUrl } from '../src/game/inventory/icons';
import { ASSET_URLS } from '../src/game/assets';

test('wild patches match server fixtures and never touch across chunks', () => {
  const w = new ChunkWorld(1,16,3);
  for (let cx=-20; cx<=20; cx++) {
    const cells = w.ensureChunk(cx,1).chunk.flora.flatMap((v,i) => v === 'wild-wheat' ? [i] : []);
    assert.ok(cells.length <= 4);
    for (const i of cells) assert.ok(i >= 16 && i < 240 && i%16 > 0 && i%16 < 15);
    if (cx === -11) assert.deepEqual(cells,[20,36,37]);
    if (cx === 5) assert.deepEqual(cells,[156,157,172,173]);
  }
  assert.ok(!w.ensureChunk(0,0).chunk.flora.includes('wild-wheat'));
});

test('field journal and tools keep destructive actions distinct', () => {
  const w = new ChunkWorld(1,16,3);
  w.ensureChunk(0,0);
  const target = (hand = '') => farmTarget(8,8,w.floraAt(8,8),hand)?.kind;
  assert.equal(target(),undefined);
  assert.equal(target('wood-hoe'),'till');
  for (const [flora,hand,kind] of [
    ['tilled','wood-hoe','sow'],['tilled','stone-shovel','restore'],
    ['wheat-sown','wood-hoe','uproot'],['wheat-sprout','stone-hoe','uproot'],
    ['wheat-heading','stone-sickle',undefined],['wheat-ripe','','reap'],
    ['stubble','wood-hoe','clear-stubble'], ['wild-wheat','','wild-wheat'],
    ['wheat-cut','wood-hoe',undefined],
  ] as const) {
    w.applyCell({x:8,y:8,layers:{flora}});
    assert.equal(target(hand),kind);
    assert.ok(existsSync('public'+ASSET_URLS[flora]));
  }
  w.applyCell({x:8,y:8,layers:{flora:null}});
  assert.equal(target('stone-hoe'),'till');
  for (const slug of ['wood-hoe','stone-hoe','stone-sickle','stone-shovel']) {
    assert.ok(heldItem(slug));
    assert.ok(itemIconUrl(slug)?.startsWith('data:image/svg'));
  }
  for (const slug of ['wheat-grain','wheat-sheaf']) assert.ok(existsSync('public'+itemIconUrl(slug)));
});
