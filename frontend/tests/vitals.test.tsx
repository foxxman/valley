import test from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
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

test('rest HUD exposes cap, time, comfort and keyboard actions', () => {
  const v = readVitals(snapshot)!;
  const html = renderToStaticMarkup(<VitalsHud v={v} act={() => {}} />);
  for (const text of ['50/55', '26 с', 'Комфорт 60/100', 'E · Встать']) assert.ok(html.includes(text));
  assert.equal(pace(v, false, true), 0);
  const awake = { ...v, rest: { ...v.rest, kind: '' } };
  assert.equal(pace(awake, false, true), 1.6);
  assert.equal(pace({ ...awake, fatigue: 100 }, false, true), 1);
  assert.equal(pace({ ...awake, stamina: 0 }, true, true), 0.5);
  for (const input of [null, {}, { ...v, rest: null }, { ...v, food: -1 }, { ...v, stamina: NaN }])
    assert.equal(readVitals(input), undefined);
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
