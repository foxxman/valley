import test from 'node:test';
import assert from 'node:assert/strict';
import { layoutNames, Nameplate } from '../src/game/visual/nameplates';

function plate(name: string, x: number, y: number, talking = true) {
  const make = (width: number, height: number) => ({
    x: 0,
    y: 0,
    width,
    height,
    visible: true,
    destroyed: false,
    setOrigin() {
      return this;
    },
    setDepth() {
      return this;
    },
    setDisplaySize(w: number, h: number) {
      this.width = w;
      this.height = h;
      return this;
    },
    setVisible(v: boolean) {
      this.visible = v;
      return this;
    },
    setPosition(x: number, y: number) {
      this.x = x;
      this.y = y;
      return this;
    },
    destroy() {
      this.destroyed = true;
    },
  });
  const scene = {
    textures: { exists: () => true },
    add: { text: () => make(name.length * 7 + 6, 14), image: () => make(0, 0) },
  };
  const p = new Nameplate(scene, name);
  p.update(x, y, talking);
  return p;
}
function separate(plates: Nameplate[]) {
  const boxes = plates.flatMap((p) => (p.talking ? [p.label, p.icon!] : [p.label]));
  for (const [i, a] of boxes.entries())
    for (const b of boxes.slice(i + 1)) {
      assert.ok(
        Math.abs(a.x - b.x) >= (a.width + b.width) / 2 || a.y <= b.y - b.height || b.y <= a.y - a.height,
      );
    }
}

test('neighbouring bubbles stay centered independently of name lengths, order and negative coordinates', () => {
  for (const a of [3, 4, 6, 24])
    for (const b of [3, 5, 14, 24]) {
      const left = plate('A'.repeat(a), -16, 10);
      const right = plate('B'.repeat(b), 16, 10);
      for (const pair of [
        [left, right],
        [right, left],
      ]) {
        layoutNames(pair);
        separate(pair);
        assert.equal(left.icon?.x, -16);
        assert.equal(right.icon?.x, 16);
        assert.equal(left.label.y, right.label.y);
      }
    }
});

test('shared rows keep names and icons apart for a crowd, stacked actors and a local player', () => {
  const top = plate('Рада', 50, 0),
    bottom = plate('BirchLongName', 50, 32);
  layoutNames([top, bottom]);
  separate([top, bottom]);
  assert.ok(Math.abs(bottom.icon!.x - 50) >= 24);
  layoutNames([bottom], { x: 50, y: 19 });
  assert.notEqual(bottom.icon!.x, 50);
  layoutNames([bottom]);
  assert.equal(bottom.icon!.x, 50);
  const crowd = Array.from({ length: 64 }, (_, i) =>
    plate('Житель · Устал', (i % 8) * 32, Math.floor(i / 8) * 32, i % 3 !== 0),
  );
  layoutNames(crowd);
  separate(crowd);
});

test('plain names, roof hiding, conversation end and disposal never leave a stale bubble', () => {
  const p = plate('Ива', 1, 1, false);
  assert.equal(p.icon, undefined);
  p.update(8, 6, true);
  const icon = p.icon!;
  p.setVisible(false);
  assert.ok(!icon.visible && !p.label.visible);
  p.setVisible(true);
  assert.ok(icon.visible);
  p.update(15, 17, false);
  assert.ok(!icon.visible);
  assert.equal(p.label.y, 17);
  p.update(21, 24, true);
  assert.equal(p.icon, icon);
  assert.equal(icon.x, 21);
  p.destroy();
  assert.ok(icon.destroyed && p.label.destroyed);
});
