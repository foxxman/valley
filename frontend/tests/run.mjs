import { build } from 'esbuild';
import { readdir, mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';

const dir = await mkdtemp(join(tmpdir(), 'valley-tests-'));
try {
  const files = (await readdir('tests')).filter(name => name.endsWith('.test.ts'));
  if (!files.length) throw new Error('No test files');
  for (const name of files) {
    const outfile = join(dir, name + '.mjs');
    await build({ entryPoints: [join('tests', name)], bundle: true, platform: 'node', format: 'esm', outfile });
    await import(pathToFileURL(outfile).href);
  }
} finally {
  await rm(dir, { recursive: true, force: true });
}
