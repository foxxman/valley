import test, { type TestContext } from 'node:test';
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { JSDOM } from 'jsdom';
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { CraftModal } from '../src/game/craft/CraftModal';
import { InventoryModal } from '../src/game/inventory/InventoryModal';
import { Placement } from '../src/game/placement/Placement';
import { StorageModal } from '../src/game/storage/StorageModal';
import { storageChanged } from '../src/game/storage/rules';
import { openGameChannel } from '../src/game/net/channel';

const slot = (slug: string, index = 0, quantity = 1) => ({
  index,
  quantity,
  item: { slug, id: slug, iconKey: slug, name: slug, description: '', maxStack: slug === 'wood' ? 99 : 1 },
});
const bag = { capacity: 20, slots: [slot('wood', 0, 8), slot('chest', 1), slot('workbench', 2)] };
const inventory = { status: 'ready' as const, inventory: bag };
const noop = () => {};

function mount(t: TestContext) {
  const dom = new JSDOM('<main></main>', { url: 'http://localhost/' });
  const win = dom.window;
  win.HTMLElement.prototype.scrollIntoView = noop;
  const previous = new Map();
  function install(key: string, value: unknown) {
    previous.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
    Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
  }
  install('window', win);
  install('document', win.document);
  install('location', win.location);
  install('HTMLSelectElement', win.HTMLSelectElement);
  install('IS_REACT_ACT_ENVIRONMENT', true);
  const root = createRoot(document.querySelector('main')!);
  t.after(async () => {
    await act(async () => root.unmount());
    win.close();
    for (const [key, descriptor] of previous) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor);
      else Reflect.deleteProperty(globalThis, key);
    }
  });
  return {
    install,
    render: (element: React.ReactNode) => act(async () => root.render(element)),
    key: (code: string, options = {}) =>
      act(async () => {
        win.dispatchEvent(new win.KeyboardEvent('keydown', { code, cancelable: true, ...options }));
      }),
    click: (selector: string) =>
      act(async () => {
        const button = document.querySelector<HTMLButtonElement>(selector);
        assert.ok(button, selector);
        button.click();
      }),
  };
}

test('inventory limits placement to chest and workbench, supports keyboard, cancel and click', async (t) => {
  const { render, key, click } = mount(t);
  const placed: number[] = [];
  await render(<InventoryModal view={inventory} onPlace={(s) => placed.push(s.index)} onClose={noop} />);
  await key('KeyE');
  assert.equal(document.querySelector('.item-actions'), null);
  await key('ArrowRight');
  await key('KeyE');
  assert.equal(document.querySelectorAll('.item-actions button').length, 1);
  await key('Escape');
  assert.equal(document.querySelector('.item-actions'), null);
  await key('KeyE');
  await key('KeyE');
  await click('.inventory-cell:nth-child(3)');
  await click('[aria-expanded]');
  await click('.item-actions button');
  assert.deepEqual(placed, [1, 2]);
});

test('placement cancellation and blocked cells send nothing, confirmation uses selected slot and tile', async (t) => {
  const { render, key, install } = mount(t);
  const cells = Array.from({ length: 25 }, (_, i) => ({
    x: (i % 5) - 2,
    y: Math.floor(i / 5) - 2,
    free: i !== 12,
  }));
  const result = { ...bag, cell: { x: 1, y: 1, layers: { feature: 'workbench' } } };
  const posts = [],
    applied = [];
  let closed = 0;
  const bridge = { read: () => ({ cells, left: 0, top: 0, size: 32 }), apply: (data) => applied.push(data) };
  const game = { events: new EventEmitter(), scale: new EventEmitter(), registry: { get: () => bridge } };
  install('fetch', async (url, init) => {
    posts.push([url, JSON.parse(init.body)]);
    return Response.json(result);
  });
  const dialog = <Placement game={game} gameId="g" slot={bag.slots[2]} close={() => closed++} />;
  await render(dialog);
  assert.equal(document.querySelectorAll('.placement-grid button').length, 25);
  await key('ArrowUp');
  await key('KeyE');
  await key('Escape');
  assert.equal(closed, 1);
  assert.equal(posts.length, 0);
  await render(null);
  await render(dialog);
  await key('ArrowRight');
  await key('KeyE');
  assert.deepEqual(posts, [['/api/games/g/actions/place', { x: 1, y: 1, kind: 'workbench', slot: 2 }]]);
  assert.deepEqual(applied, [result]);
  assert.equal(closed, 2);
});

test('craft menu uses current selection, prevents held Enter and sends station only at workbench', async (t) => {
  const { render, key, install } = mount(t);
  const recipes = ['chest', 'workbench', 'special'].map((slug) => ({
    slug,
    requiredStation: slug === 'special' ? 'workbench' : undefined,
    result: { ...slot(slug).item, quantity: 1 },
    ingredients: [{ ...slot('wood').item, quantity: 4 }],
  }));
  const posts = [];
  install('fetch', async (_, init) => {
    posts.push(JSON.parse(init.body));
    return Response.json(bag);
  });
  const props = {
    gameId: 'g',
    inventory,
    recipes: { status: 'ready' as const, recipes },
    onInventory: noop,
    onClose: noop,
  };
  await render(<CraftModal {...props} />);
  assert.equal(document.querySelectorAll('[role=option]').length, 2);
  await key('ArrowDown');
  await key('Enter');
  await key('Enter', { repeat: true });
  const station = { x: -2, y: 0 };
  await render(<CraftModal {...props} station={station} />);
  await key('ArrowDown');
  await key('NumpadEnter');
  await render(
    <CraftModal {...props} inventory={{ status: 'ready', inventory: { capacity: 20, slots: [] } }} />,
  );
  await key('Enter');
  assert.deepEqual(posts, [{ recipe: 'workbench' }, { recipe: 'special', station }]);
});

test('open chest refreshes on matching messages and reconnect, ignores late reads and other rooms', async (t) => {
  const { render, install } = mount(t);
  const events = new EventEmitter();
  let socket;
  install(
    'WebSocket',
    class {
      constructor() {
        socket = this;
      }
      close() {}
    },
  );
  const channel = openGameChannel({
    gameId: 'g',
    selfId: 'p',
    x: 0,
    y: 0,
    onPresence: noop,
    onMap: noop,
    onSubscribed: () => events.emit(storageChanged),
    onChest: (x, y) => events.emit(storageChanged, `${x},${y}`),
  });
  const receive = (payload, room = 'game:g', type = 'chest') =>
    act(async () => {
      socket.onmessage({ data: JSON.stringify({ room, type, payload }) });
    });
  const target = { x: -1, y: 0 };
  const reads = [];
  install('fetch', async (url) => {
    if (url.endsWith('/inventory')) return Response.json(bag);
    assert.equal(url, '/api/games/g/chests/-1/0');
    return new Promise((resolve) =>
      reads.push((quantity) =>
        resolve(
          Response.json({
            capacity: 20,
            slots: [slot('wood', 0, quantity)],
          }),
        ),
      ),
    );
  });
  await render(
    <StorageModal game={{ events }} gameId="g" target={target} nearby={[target]} onBag={noop} close={noop} />,
  );
  await receive(target, 'game:other');
  await receive({ x: 0, y: 1 });
  await receive({ x: -1.2, y: 0 });
  assert.equal(reads.length, 1);
  await receive(target);
  await act(async () => reads[1](5));
  await act(async () => reads[0](2));
  const count = () =>
    document.querySelector('.storage-pair section:last-child .inventory-count')?.textContent;
  assert.equal(count(), '5');
  await receive({}, 'game:g', 'snapshot');
  await act(async () => reads[2](7));
  assert.equal(count(), '7');
  await render(null);
  assert.equal(events.listenerCount(storageChanged), 0);
  channel.close();
});

test('chest shortcuts transfer one, a stack or between chests and block a full destination', async (t) => {
  const { render, key, install, click } = mount(t);
  const posts = [];
  const events = new EventEmitter();
  let full = false;
  install('fetch', async (url, init) => {
    if (init.method === 'POST') {
      posts.push(JSON.parse(init.body));
      return Response.json({});
    }
    if (url.endsWith('/inventory')) return Response.json(bag);
    return Response.json({
      capacity: 20,
      slots: full ? Array.from({ length: 20 }, (_, i) => slot('chest', i)) : [slot('wood', 0, 3)],
    });
  });
  const target = { x: 1, y: 0 };
  let closed = false;
  await render(
    <StorageModal
      game={{ events }}
      gameId="g"
      target={target}
      nearby={[target, { x: -1, y: 0 }]}
      onBag={noop}
      close={() => {
        closed = true;
      }}
    />,
  );
  await key('KeyE', { shiftKey: true });
  await click('.storage-pair section:first-child .inventory-cell:nth-child(5)');
  await key('ArrowRight');
  await key('KeyE');
  await key('KeyQ');
  await key('Tab');
  await key('KeyE');
  full = true;
  await act(async () => {
    events.emit(storageChanged, '1,0');
  });
  await key('KeyE');
  await key('Escape');
  assert.ok(closed);
  assert.deepEqual(posts, [
    { from: 'bag', to: '1,0', slot: 0, itemId: 'wood', expected: 8, quantity: 1 },
    { from: '1,0', to: 'bag', slot: 0, itemId: 'wood', expected: 3, quantity: 3 },
    { from: '1,0', to: '-1,0', slot: 0, itemId: 'wood', expected: 3, quantity: 3 },
  ]);
});
