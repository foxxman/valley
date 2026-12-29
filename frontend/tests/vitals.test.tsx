import { ChunkWorld } from '../src/game/world/chunkWorld';
import { FloraKind, wildBerries } from '../src/game/world/flora';
import test from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { JSDOM } from 'jsdom';
import { renderToStaticMarkup } from 'react-dom/server';
import { VitalsHud } from '../src/game/ui/VitalsHud';
import { readVitals, pace } from '../src/game/ui/vitals';
import { itemIconUrl } from '../src/game/inventory/icons';
import { isPlaceable, blocksMovement, furnishingNames, restSpot } from '../src/game/world/features';
import { actionTarget, dismantleTarget } from '../src/game/world/gatherTarget';

const snapshot = {
  health: 60,
  stamina: 50,
  max: 55,
  food: 0,
  fatigue: 84,
  remaining: 0,
  bonus: 0,
  seconds: 26,
  rest: { kind: 'bed', x: 0, y: -1, comfort: 60 },
};

test('rest HUD keeps the stamina cap and exposes rest details through the fatigue tooltip', () => {
  const v = readVitals(snapshot)!;
  const html = renderToStaticMarkup(<VitalsHud v={v} />);
  assert.equal(html.match(/<svg /g)?.length, 4);
  for (const name of ['Здоровье', 'Силы', 'Сытость', 'Усталость'])
    assert.ok(html.includes(`role="tooltip">${name}<`));
  for (const text of ['50/55', '26 с', 'Комфорт 60/100', 'Сон']) assert.ok(html.includes(text));
  assert.equal(pace(v, false, true), 0);
  const awake = { ...v, rest: { ...v.rest, kind: '' } };
  assert.equal(pace(awake, false, true), 1.6);
  assert.equal(pace({ ...awake, fatigue: 100 }, false, true), 1);
  assert.equal(pace({ ...awake, stamina: 0 }, true, true), 0.5);
  for (const input of [null, {}, { ...v, rest: null }, { ...v, food: -1 }, { ...v, stamina: NaN }])
    assert.equal(readVitals(input), undefined);
});

test('HUD contains only four meters and no buttons, even during sleep or a vigor bonus', () => {
  for (const kind of ['', 'sit', 'sleep', 'chair', 'campfire', 'bed', 'soft-bed', 'royal-bed']) {
    const v = { ...snapshot, rest: { ...snapshot.rest, kind }, seconds: 0, remaining: 61, bonus: 0.15 };
    const html = renderToStaticMarkup(<VitalsHud v={v} />);
    const hud = JSDOM.fragment(html).querySelector('.vitals-hud')!;
    assert.equal(hud.children.length, 4);
    assert.equal(hud.querySelectorAll('[role=meter]').length, 4);
    assert.equal(hud.querySelector('button'), null);
    const tooltip = hud.querySelector('[aria-label="Усталость"] [role=tooltip]')!.textContent!;
    assert.match(tooltip, /Бодрость −15% · 2 мин/);
    assert.equal(tooltip.includes('Усталость на минимуме'), !!kind);
    assert.equal(tooltip.includes('Комфорт'), !['', 'sit', 'sleep'].includes(kind));
    assert.equal(tooltip.includes('Отдых'), ['sit', 'campfire', 'chair'].includes(kind));
  }
});

test('furnishings have images, collision rules and exposed interactions', () => {
  for (const kind of Object.keys(furnishingNames)) {
    assert.ok(isPlaceable(kind));
    assert.ok(existsSync('public' + itemIconUrl(kind)), kind);
    assert.equal(blocksMovement(kind), kind !== 'rug');
    assert.equal(dismantleTarget(1, 0, kind, null)?.kind, kind);
    const target = actionTarget(
      () => null,
      () => false,
      () => 'grass',
      0,
      0,
      { x: 1, y: 0 },
      () => kind,
    );
    assert.equal(target?.action === 'open', restSpot(kind));
  }
  assert.equal(isPlaceable('constructor'), false);
});

test('wild berry overlays match negative coordinates and respect action priority', () => {
  assert.ok(wildBerries(FloraKind.Grass1, -1, -1));
  assert.ok(!wildBerries(FloraKind.Grass1, 0, -1));
  assert.ok(!wildBerries(FloraKind.Flower1, -1, -1));
  const target = (tree: boolean) => actionTarget(() => FloraKind.Grass1, () => tree, () => 'grass',
    -2, -1, {x:1,y:0}, () => null);
  assert.equal(target(false)?.kind, 'berries');
  assert.equal(target(true)?.kind, 'tree');
  assert.ok(existsSync('public/assets/vegetation/berries.png'));
});

test('harvest leaves a visible bush until the shared ripening patch arrives', () => {
  const world = new ChunkWorld(152, 16, 3);
  const target = () => actionTarget(world.floraAt.bind(world), () => false, () => 'grass',
    5, 8, { x: 1, y: 0 }, () => null);
  world.ensureChunk(0, 0);
  assert.equal(target()?.kind, 'berries');
  const picked = { x: 5, y: 8, layers: { flora: 'berry-bush' } };
  world.applyCell(picked);
  assert.equal(world.floraAt(5, 8), FloraKind.BerryBush);
  assert.equal(target(), null);
  assert.ok(existsSync('public/assets/vegetation/berry_bush.png'));
  const restored = new ChunkWorld(152, 16, 3);
  restored.loadCells([picked]);
  restored.ensureChunk(0, 0);
  assert.equal(restored.floraAt(5, 8), FloraKind.BerryBush);
  world.applyCell({ x: 5, y: 8, layers: { flora: 'grass-1' } });
  assert.equal(target()?.kind, 'berries');
});
