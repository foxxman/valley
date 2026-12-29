import test from 'node:test';
import assert from 'node:assert/strict';
import { catalog, searchIndex } from '../src/game/guide/catalog';
import { notes } from '../src/game/guide/notes';
import { furnishingNames } from '../src/game/world/features';

test('every field guide link resolves without API data and all sections are reachable', () => {
  const pages = catalog([]);
  assert.equal(pages.size, notes.length);
  assert.equal(new Set(notes.map(n => n.group)).size, 15);
  for (const page of notes) {
    assert.ok(page.body && page.title);
    for (const id of page.links) assert.ok(pages.has(id), id);
  }
  for (const id of Object.keys(furnishingNames)) assert.ok(pages.has(id), id);
});

test('search ranks Russian titles, synonyms, inflections, keyboard commands and typos', () => {
  const search = searchIndex(catalog([]));
  for (const [term,id] of Object.entries({
    ' КОСТЕР ': 'campfire', 'зайцы':'rabbit', 'дрова':'wood', 'как рубить дерево':'tree',
    'куда складывать':'chest', 'как сделать сундук':'chest', 'каменным топором':'stone-axe',
    'хотбар':'hotbar', 'быстрый доступ':'hotbar', 'топар':'wood-axe', 'WASD':'controls', 'как плавать':'water',
  })) assert.equal(search(term)[0]?.id, id, term);
  for (const term of ['   ', '???', 'несуществующий', 'сундук несуществующий']) assert.deepEqual(search(term), []);
});

test('recipes drive quantities, names, stacks, reverse links and searchable new items', () => {
  const part = (slug: string, name: string) => ({slug, name, maxStack: 77, iconKey: slug, quantity: 6});
  const recipe = {slug:'new', ingredients:[part('wood','Бревно')], result:part('new','Деталь')};
  const pages = catalog([recipe, {...recipe,slug:'alternative'}]);
  assert.deepEqual(pages.get('wood')!.uses,['new']);
  assert.equal(pages.get('wood')!.part?.maxStack,77);
  assert.equal(pages.get('new')!.recipes.length,2);
  assert.ok(searchIndex(pages)('бревно').some(page => page.id === 'new'));
  assert.equal(catalog([]).get('wood')!.title,'Древесина');
});
