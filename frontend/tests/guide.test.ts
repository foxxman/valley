import test from 'node:test';
import assert from 'node:assert/strict';
import { catalog, searchIndex } from '../src/game/guide/catalog';
import { controls, notes } from '../src/game/guide/notes';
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
    'хотбар':'hotbar', 'быстрый доступ':'hotbar', 'топар':'wood-axe', 'WASD':'controls', 'меню игры':'controls', 'выход в лобби':'controls', 'как плавать':'water',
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

test('harvest articles explain the two paths and collecting an unfinished batch', () => {
  const pages = catalog([]);
  const find = searchIndex(pages);
  for (const [term,id] of [['сушилка','drying-rack'],['сушка в поле','stook'],
    ['молотильный цеп','flail'],['обмолот руками','hand-thresh'],['развязать тюк','straw-bale'],
    ['молотильная площадка','threshing-floor']]) {
    assert.ok(find(term).some(p=>p.id===id),term);
  }
  for (const [a,b] of [['drying-rack','stook'],['flail','threshing-floor'],['straw','straw-bale'],['hand-thresh','dry-sheaf']]) {
    assert.ok(pages.get(a)?.links.includes(b));
    assert.ok(pages.get(b)?.links.includes(a));
  }
  assert.match(pages.get('flail')!.body,/5 зерна и 2 соломы/);
  assert.match(pages.get('threshing-floor')!.body,/G/);
});

test('guide documents rest hotkeys and both ways to stand up', () => {
  const pages = catalog([]);
  for (const id of ['rest', 'sleep']) assert.match(pages.get(id)!.body, /E, WASD или .*стрел/);
  assert.match(pages.get('fatigue')!.body, /луну.*Tab/);
  assert.match(new Map(controls.map(([key, text]) => [key, text])).get('WASD / стрелки')!, /Встать/);
  assert.ok(controls.some(([key]) => key === 'C / Z'));
});

test('barter explains exclusive conversations, gifts and confirmation', () => {
 const pages=catalog([]);
 const body=pages.get('barter')!.body;
 for(const term of ['облачко с тремя точками','занят','двух жителей','T','Esc'])assert.ok(body.includes(term));
 for(const term of ['подарка','0','Указать','готовность обоих'])assert.ok(pages.get('offer')!.body.includes(term));
 assert.ok(searchIndex(pages)('торговля').some(x=>x.id==='barter'));
});
