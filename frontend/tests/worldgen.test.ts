import { strictEqual } from 'node:assert';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { generateChunkTerrain } from '../src/game/world/generate-chunk';

test('world v1 still matches the shared Go/TS fixtures', () => {
  const fixtures = JSON.parse(readFileSync('../backend/internal/worldgen/testdata/v1.json', 'utf8'));
  for (const { seed, cx, cy, sha256 } of fixtures) {
    const { tiles, trees, flora } = generateChunkTerrain(seed, cx, cy, 16);
    const cells = tiles.map((tile, i) => [tile, trees[i], flora[i] ?? '']);
    const actual = createHash('sha256').update(JSON.stringify(cells)).digest('hex');
    strictEqual(actual, sha256, `seed ${seed}, chunk (${cx}, ${cy})`);
  }
});
