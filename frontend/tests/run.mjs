import { build } from 'esbuild';
import { readdir, mkdtemp, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';

const dir = await mkdtemp(join('node_modules', '.valley-tests-'));
try {
  const files = (await readdir('tests')).filter(name => /\.test\.tsx?$/.test(name));
  if (!files.length) throw new Error('No test files');
  for (const name of files) {
    const outfile = join(dir, name + '.mjs');
    await build({ entryPoints: [join('tests', name)], bundle: true, packages: 'external', platform: 'node', format: 'esm', outfile });
    await import(pathToFileURL(outfile).href);
  }
} finally {
  await rm(dir, { recursive: true, force: true });
}
