import test from 'node:test';
import assert from 'node:assert/strict';
import { ChunkWorld } from '../src/game/world/chunkWorld';
import { supportsGenerator } from '../src/game/world/version';

test('v1 snapshots remain readable and unknown versions are rejected', () => {
  const original = new ChunkWorld(42);
  original.ensureChunk(-1, 0);
  const snapshot = original.toSnapshot();
  assert.equal(snapshot.generatorVersion, 1);
  delete snapshot.generatorVersion;
  assert.deepEqual(ChunkWorld.fromSnapshot(snapshot).toSnapshot(), original.toSnapshot());
  assert.throws(() => ChunkWorld.fromSnapshot({ ...snapshot, generatorVersion: 3 }));
  assert.equal(supportsGenerator(undefined), false);
  assert.equal(supportsGenerator('1'), false);
});
