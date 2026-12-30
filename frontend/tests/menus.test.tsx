import { Hotbar, quickAction, useHotbar } from '../src/game/inventory/Hotbar';
import { Guide } from '../src/game/guide/Guide';
import { readFileSync } from 'node:fs';
import { GameMenu } from '../src/game/ui/GameMenu';
import { MemoryRouter, useNavigate, Routes, Route } from 'react-router-dom';
import { SessionProvider } from '../src/auth/session';
import { LobbyPage } from '../src/lobby/LobbyPage';
import { MyGamesDialog } from '../src/lobby/dialogs';
import { WorldLoading } from '../src/app/Backdrop';
import test, { type TestContext } from 'node:test';
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { JSDOM } from 'jsdom';
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { CraftModal } from '../src/game/craft/CraftModal';
import { InventoryModal } from '../src/game/inventory/InventoryModal';
import { roofConfirmation } from '../src/game/roof/plan';
import { Placement } from '../src/game/placement/Placement';
import { StorageModal } from '../src/game/storage/StorageModal';
import { interactionMapChanged, storageChanged } from '../src/game/storage/rules';
import { watchInteractions } from '../src/game/storage/interaction';
import { useInventory } from '../src/game/inventory/useInventory';
import { ChunkWorld } from '../src/game/world/chunkWorld';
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
    // JSDOM has no default keyboard activation for buttons.
    press: (code: string, options = {}) =>
      act(async () => {
        const target = document.activeElement as HTMLElement;
        const event = new win.KeyboardEvent('keydown', { code, key: code, bubbles: true, cancelable: true, ...options });
        if (target.dispatchEvent(event) && code === 'Enter' && target instanceof win.HTMLButtonElement) {
          target.click();
        }
      }),
    click: (selector: string) =>
      act(async () => {
        const button = document.querySelector<HTMLButtonElement>(selector);
        assert.ok(button, selector);
        button.click();
      }),
  };
}

test('inventory supports chest and workbench placement, supports keyboard, cancel and click', async (t) => {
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
  const { render, key, install, press } = mount(t);
  const cells = Array.from({ length: 25 }, (_, i) => ({
    x: (i % 5) - 2,
    y: Math.floor(i / 5) - 2,
    free: i !== 12,
  }));
  const result = { ...bag, cell: { x: 1, y: 1, layers: { feature: 'workbench' } } };
  const posts = [],
    applied = [];
  let closed = 0;
  const bridge = { syncPosition: async () => true, read: () => ({ cells, left: 0, top: 0, size: 32 }), apply: (data) => applied.push(data) };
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
  await press('Tab', { shiftKey: true });
  assert.match(document.activeElement?.textContent ?? '', /Отмена/);
  await press('Enter');
  assert.equal(closed, 2);
  assert.equal(posts.length, 0);
  await render(null);
  await render(dialog);
  await key('ArrowRight');
  await key('KeyE');
  assert.deepEqual(posts, [['/api/games/g/actions/place', { x: 1, y: 1, kind: 'workbench', slot: 2 }]]);
  assert.deepEqual(applied, [result]);
  assert.equal(closed, 3);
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

test('placement refreshes after movement and keeps the confirmed tile during position sync', async t => {
  const {render, key, install} = mount(t);
  let cx = 0;
  let acknowledge: (ok: boolean) => void;
  const bridge = {
    mask: () => 0,
    apply: noop,
    syncPosition: () => new Promise<boolean>(resolve => { acknowledge = resolve; }),
    read: () => ({
      cells: Array.from({length:25}, (_,i) => ({x:cx+i%5-2, y:Math.floor(i/5)-2, free:i!==12})),
      left:0, top:0, size:32,
    }),
  };
  const game = {events:new EventEmitter(), scale:new EventEmitter(), registry:{get:()=>bridge}};
  const posts = [];
  install('fetch', async (_,init) => {
    posts.push(JSON.parse(init.body));
    return Response.json({slots:[]});
  });
  await render(<Placement game={game} gameId="g" slot={slot('wood-wall',4)} close={noop}/>);
  cx = 2;
  await act(async () => { game.events.emit('placementChanged'); });
  await key('ArrowRight');
  assert.match(document.querySelector('.placement-hud strong')!.textContent!, /3, 1/);
  await key('KeyE');
  assert.equal(posts.length,0);
  cx = 3;
  await act(async () => { acknowledge(true); });
  assert.deepEqual(posts,[{x:3,y:1,slot:4,kind:'wood-wall'}]);
});

test('only the matching server acknowledgement releases a placement, disconnect cancels it', async t => {
  const {install} = mount(t);
  let socket;
  const sent = [];
  install('WebSocket', class {
    static OPEN = 1;
    readyState = 1;
    constructor() { socket = this; }
    send(data) { sent.push(JSON.parse(data)); }
    close() {}
  });
  const channel = openGameChannel({
    gameId:'g', selfId:'p', x:0, y:0,
    onPresence:noop, onMap:noop, onSubscribed:noop, onChest:noop,
  });
  const first = channel.syncPosition(32, 64);
  assert.deepEqual(sent[0], {type:'position', room:'game:g', payload:{x:32,y:64,ack:1}});
  const ack = (n: number) => socket.onmessage({data:JSON.stringify({type:'positionAck',room:'game:g',payload:n})});
  ack(1);
  assert.equal(await first, true);
  const second = channel.syncPosition(48, 64);
  ack(1);
  socket.onclose();
  assert.equal(await second, false);
  channel.close();
});

test('roof preview disables unsupported areas and spends across stacks when supported', async t => {
  const {render, install, key} = mount(t);
  const cells = Array.from({length:25}, (_,i)=>({x:i%5,y:Math.floor(i/5),free:true}));
  let unsupported = true;
  const bridge = {
    syncPosition:async()=>true, apply:noop, read:()=>({cells, left:0,top:0,size:32}),
    plan:()=>({cells,unsupported:unsupported ? [cells[3]] : [],error:unsupported ? 'roof_unsupported':null}),
  };
  const game = {events:new EventEmitter(),scale:new EventEmitter(),registry:{get:()=>bridge}};
  const posts = [];
  install('fetch', async (_,init) => {
    posts.push(JSON.parse(init.body));
    return Response.json({slots:[],cell:{x:2,y:2,layers:{roof:'roof-tile'}}});
  });
  const dialog = (available:number)=><Placement game={game} gameId="g" slot={slot('roof-tile',2,7)}
    available={available} close={noop}/>;
  await render(dialog(27));
  assert.equal(document.querySelectorAll('.roof-preview .unsupported').length,1);
  await key('KeyE');
  unsupported=false;
  await render(dialog(7));
  await key('KeyE');
  assert.equal(posts.length,0);
  await render(dialog(27));
  await key('KeyE');
  assert.deepEqual(posts,[{x:2,y:2,slot:2,kind:'roof-tile',roofPlan:roofConfirmation({x:2,y:2},cells)}]);
});

test('room broadcast applies the collapse and its rubble as one batch to a second player', t => {
  const {install} = mount(t);
  let socket;
  install('WebSocket', class { constructor(){socket=this;} close(){} });
  const updates = [];
  let refreshes = 0;
  const channel = openGameChannel({onMapInvalid:()=>refreshes++, gameId:'g', selfId:'observer', x:1, y:1, onPresence:noop,
    onChest:noop, onSubscribed:noop, onMap:(cell,extra)=>updates.push([cell,...(extra ?? [])])});
  const cell = {revision:18,x:1,y:0,layers:{feature:null}};
  const cells = [{x:1,y:1,layers:{roof:null,rubble:'1'}},{x:2,y:1,layers:{roof:null,rubble:'1'}}];
  const send = (room:string,payload:unknown)=>socket.onmessage({data:JSON.stringify({type:'map',room,payload})});
  send('game:another',{...cell,cells});
  send('game:g',{...cell,cells:[cells[0],null]});
  send('game:g',{...cell,layers:{roof:123}});
  send('game:g',{...cell,revision:undefined});
  assert.equal(refreshes,3);
  send('game:g',{...cell,cells});
  assert.deepEqual(updates,[[cell,...cells]]);
  channel.close();
});

for (const change of ['area','shape','support','covered','disconnected','moved','stable']) {
  test('roof confirmation waits for position and rechecks the room: ' + change, async t => {
    const {render,install,key} = mount(t);
    let finish!: (ok:boolean) => void;
    const sync = new Promise<boolean>(resolve => {finish=resolve;});
    let changed = false;
    let requests = 0, applied = 0, closed = 0, synchronizations = 0;
    const cells = Array.from({length:25},(_,i)=>({x:i%5,y:Math.floor(i/5),free:true}));
    const bridge = {
      syncPosition:()=>{synchronizations++;return sync;},
      read:()=>({
        cells:cells.map(c=>({...c,x:c.x+(changed && change==='moved'?5:0),
          free:!(changed && change==='covered' && c.x===2 && c.y===2)})),
        left:0,top:0,size:32,
      }),
      plan:()=>({
        cells:changed && change==='area'?cells.slice(1):changed && change==='shape'?[...cells.slice(1), {x:5,y:2}]:cells,
        unsupported:[],error:changed && change==='support'?'roof_unsupported':null,
      }),
      apply:()=>{applied++;},
    };
    const game = {events:new EventEmitter(),scale:new EventEmitter(),registry:{get:()=>bridge}};
    install('fetch',async (_,init)=>{
      requests++;
      assert.deepEqual(JSON.parse(init.body),{x:2,y:2,slot:3,kind:'roof-tile',roofPlan:roofConfirmation({x:2,y:2},cells)});
      return Response.json({capacity:20,slots:[],cell:{x:2,y:2,layers:{roof:'roof-tile'}}});
    });
    await render(<Placement game={game} gameId="g" slot={slot('roof-tile',3,25)} close={()=>{closed++;}}/>);
    await key('KeyR');
    await key('KeyE');
    await key('KeyE');
    assert.equal(synchronizations,1);
    assert.equal(requests,0);
    changed = true;
    await act(async()=>{finish(change!=='disconnected');});
    const expected = change==='stable'?1:0;
    assert.deepEqual([requests,applied,closed],[expected,expected,expected]);
  });
}

test('bag updates survive a chest closing mid-transfer and supersede delayed reads', async t => {
  const { render, key, install } = mount(t);
  const current = { ...bag, bagVersion: 3 };
  const committed = { ...bag, bagVersion: 4, slots: [] };
  let finish!: (response: Response) => void;
  let session!: ReturnType<typeof useInventory>;
  install('fetch', async (url, init) => {
    if (init.method === 'POST') return new Promise<Response>(resolve => { finish = resolve; });
    return Response.json(url.endsWith('/inventory') ? current : { capacity: 20, slots: [] });
  });
  const target = { x: 1, y: 0 };
  const game = { events: new EventEmitter() };
  function Game({ open, id }: { open: boolean; id: string }) {
    session = useInventory(id, 'player');
    return open ? <StorageModal game={game} gameId={id} target={target} nearby={[target]}
      onBag={session.replaceInventory} onRefreshInventory={session.refreshInventory} close={noop}/> : null;
  }
  await render(<Game open id="g"/>);
  await key('KeyE');
  await render(<Game open={false} id="g"/>);
  await act(async () => finish(Response.json({ bag: committed })));
  assert.deepEqual(session.inventory, { status: 'ready', inventory: committed });
  await act(async () => session.refreshInventory());
  assert.deepEqual(session.inventory, { status: 'ready', inventory: committed });
  const staleCallback = session.replaceInventory;
  await render(<Game open={false} id="other"/>);
  await act(async () => staleCallback({ ...committed, bagVersion: 99 }));
  assert.deepEqual(session.inventory, { status: 'ready', inventory: current });
});

test('lost transfer response refreshes the bag even after burial closed the menu', async t => {
  const { render, key, install } = mount(t);
  let reject!: (error: Error) => void;
  install('fetch', async (url, init) => {
    if (init.method === 'POST') return new Promise<Response>((_, fail) => { reject = fail; });
    return Response.json(url.endsWith('/inventory') ? bag : { capacity: 20, slots: [] });
  });
  let refreshes = 0;
  const target = { x: 1, y: 0 };
  await render(<StorageModal game={{ events: new EventEmitter() }} gameId="g" target={target}
    nearby={[target]} onBag={noop} onRefreshInventory={() => refreshes++} close={noop}/>);
  await key('KeyE');
  await render(null);
  await act(async () => reject(new Error('connection lost')));
  assert.equal(refreshes, 1);
});

test('map replacement closes buried or removed stations and chests without closing an unrelated menu', () => {
  const events = new EventEmitter();
  const world = new ChunkWorld(1);
  const station = { x: -1, y: 0 };
  const chest = { x: 1, y: 0 };
  let craftClosed = 0, storageClosed = 0;
  const dispose = watchInteractions(events, station, [chest], () => craftClosed++, () => storageClosed++);
  const refresh = (bench, storage) => {
    world.replaceWindow({ cx: 0, cy: 0 }, [{ ...station, layers: bench }, { ...chest, layers: storage }]);
    events.emit(interactionMapChanged, world);
  };
  refresh({ feature:'workbench' }, { feature:'chest' });
  assert.deepEqual([craftClosed,storageClosed], [0,0]);
  refresh({ feature:'workbench', rubble:'1' }, { feature:'chest' });
  assert.deepEqual([craftClosed,storageClosed], [1,0]);
  refresh({ feature:'workbench' }, { feature:null });
  assert.deepEqual([craftClosed,storageClosed], [1,1]);
  world.applyCell({ ...station, layers: { feature:null } });
  world.applyCell({ ...chest, layers: { feature:'chest', rubble:'1' } });
  events.emit(interactionMapChanged, world);
  assert.deepEqual([craftClosed,storageClosed], [2,2]);
  dispose();
  assert.equal(events.listenerCount(interactionMapChanged), 0);
});

test('position correction restores the safe side and cancels a rejected interaction', async t => {
  const {install} = mount(t);
  let socket;
  const corrected = [];
  install('WebSocket', class {
    static OPEN = 1;
    readyState = 1;
    constructor() { socket = this; }
    send() {}
    close() {}
  });
  const channel = openGameChannel({
    gameId:'g',selfId:'p',x:16,y:16,onPresence:noop,onMap:noop,onSubscribed:noop,onChest:noop,
    onCorrection:(x,y) => corrected.push([x,y]),
  });
  const sync = channel.syncPosition(48,16);
  const correct = (room:string, x:unknown) => socket.onmessage({data:JSON.stringify({
    type:'positionCorrection',room,payload:{x,y:16,ack:1},
  })});
  correct('game:other',16);
  correct('game:g',null);
  correct('game:g',16);
  assert.equal(await sync,false);
  assert.deepEqual(corrected,[[16,16]]);
  channel.close();
});

test('roof UI never computes or exposes a plan through a blocked cell', async t => {
  const {render, install, key} = mount(t);
  const cells = Array.from({length:25}, (_, i) => ({x:i%5, y:Math.floor(i/5), free:i===12}));
  const bridge = {
    syncPosition:async()=>true, apply:noop, read:()=>({cells,left:0,top:0,size:32}),
    plan:(x:number,y:number)=>{
      assert.deepEqual([x,y],[2,2]);
      return {cells:[cells[12]],unsupported:[],error:null};
    },
  };
  const game = {events:new EventEmitter(),scale:new EventEmitter(),registry:{get:()=>bridge}};
  let requests = 0;
  install('fetch', async () => {requests++;return Response.json({});});
  await render(<Placement game={game} gameId="g" slot={slot('roof-tile')} close={noop}/>);
  assert.ok(document.querySelector('.roof-preview'));
  await key('ArrowRight');
  assert.equal(document.querySelector('.roof-preview'),null);
  assert.doesNotMatch(document.querySelector('.placement-hud')!.textContent!,/нужно/);
  await key('KeyE');
  assert.equal(requests,0);
});

test('stale roof rejection refreshes the map and bag without applying or retrying', async t => {
  const {render, install, key} = mount(t);
  const cells = Array.from({length:25}, (_, i) => ({x:i%5, y:Math.floor(i/5), free:true}));
  let refreshes = 0, requests = 0, commits = 0;
  const bridge = {
    syncPosition:async()=>true, apply:()=>{commits++;}, refresh:()=>{refreshes++;},
    read:()=>({cells,left:0,top:0,size:32}),
    plan:()=>({cells:[cells[12]],unsupported:[],error:null}),
  };
  const game = {events:new EventEmitter(),scale:new EventEmitter(),registry:{get:()=>bridge}};
  install('fetch', async () => {
    requests++;
    return Response.json({error:{code:'roof_changed'}},{status:409});
  });
  await render(<Placement game={game} gameId="g" slot={slot('roof-tile')} close={noop}/>);
  await key('KeyE');
  assert.deepEqual([requests,refreshes,commits],[1,1,0]);
  assert.match(document.querySelector('.placement-hud')!.textContent!,/Комната изменилась/);
});

test('main hand swaps with the selected slot and can be stowed', async t => {
  const { render, key, click } = mount(t);
  const changes: number[][] = [];
  const view = { status: 'ready' as const, inventory: {
    capacity: 20, bagVersion: 12, mainHand: 'stone-axe', slots: [slot('wood-pickaxe')],
  } };
  await render(<InventoryModal view={view} onPlace={noop} onClose={noop}
    onEquip={async (i, v) => { changes.push([i, v]); }} />);
  assert.match(document.querySelector('.equipped')!.textContent!, /Каменный топор/);
  await key('KeyE');
  await key('KeyE', {repeat: true});
  await click('#stow');
  assert.deepEqual(changes, [[0, 12], [-1, 12]]);
});

test('remote hand survives movement and older changes, strike captures hand and facing', t => {
  const { install } = mount(t);
  let socket;
  install('WebSocket', class { constructor(){ socket = this; } close(){} });
  let hand;
  const strikes = [];
  const channel = openGameChannel({gameId:'g', selfId:'me', x:1, y:1,
    onPresence: view => { hand = view.players[0]?.mainHand; },
    onChest:noop, onSubscribed:noop, onMap:noop, onStrike:(...args) => strikes.push(args)});
  const send = (type, payload) => socket.onmessage({data:JSON.stringify({type,room:'game:g',payload})});
  const playerId = 'fox';
  send('snapshot', { players: [{playerId, x:1, y:1, color:10, mainHand:'wood-axe', handVersion:1}] });
  assert.equal(hand, 'wood-axe');
  send('equipment', {playerId, mainHand:'stone-axe', handVersion:3});
  send('moved', {playerId, x:2, y:1});
  send('equipment', {playerId, mainHand:'', handVersion:2});
  assert.equal(hand, 'stone-axe');
  for (const id of ['me', playerId]) send('map', {revision:4, x:1, y:2, layers:{durability:'6'},
    strike:{playerId:id, mainHand:'stone-axe', dx:0, dy:-1}});
  assert.deepEqual(strikes, [['fox','stone-axe',{x:0,y:-1}]]);
  channel.close();
});

test('craft filters station recipes, totals stacks and updates shortages', async (t) => {
  const { render, click } = mount(t);
  const recipes = ['chest', 'wood-axe', 'wood-floor'].map((slug) => ({
    slug,
    result: { ...slot(slug).item, quantity: 2 },
    requiredStation: slug === 'wood-floor' ? 'workbench' : undefined,
    ingredients: [
      { ...slot('wood').item, quantity: 4 },
      { ...slot('stone').item, quantity: 1 },
    ],
  }));
  const props = {
    gameId: 'g',
    recipes: { status: 'ready' as const, recipes },
    onInventory: noop,
    onRefreshInventory: noop,
    onClose: noop,
  };
  await render(<CraftModal {...props} inventory={inventory} />);
  assert.equal(document.querySelectorAll('.categories button').length, 3);
  await render(<CraftModal {...props} station={{ x: 0, y: 1 }} inventory={inventory} />);
  await click('.categories button:last-child');
  assert.equal(document.querySelectorAll('[role=option]').length, 1);
  assert.match(document.querySelector('.craft-name')!.textContent!, /wood-floor × 2/);
  assert.equal(document.querySelector('[data-short=true]')?.textContent, '0 / 1');
  assert.ok(document.querySelector('.craft-create:disabled'));
  const slots = [slot('wood', 0, 2), slot('wood', 1, 3), slot('stone', 2)];
  await render(
    <CraftModal
      {...props}
      station={{ x: 0, y: 1 }}
      inventory={{ status: 'ready', inventory: { ...bag, slots } }}
    />,
  );
  assert.equal(document.querySelector('.craft-qty')?.textContent, '5 / 4');
  assert.ok(document.querySelector('.craft-create:enabled'));
});

test('world deletion checks owner, allows cancellation, retry and removes only the deleted world', async (t) => {
  const { render, click, install } = mount(t);
  const calls: string[] = [];
  install('fetch', async (url: string, init: RequestInit) => {
    if (init.method === 'GET')
      return Response.json({
        games: [
          { id: 'own', name: 'First', owner: { id: 'a' } },
          { id: 'guest', name: 'Second', owner: { id: 'b' } },
        ],
      });
    calls.push(init.method + ' ' + url);
    if (calls.length === 1) throw new Error('offline');
    return new Response(null, { status: 204 });
  });
  await render(
    <MyGamesDialog ownerId="a" onEnter={noop} onClose={noop} />,
  );
  assert.equal(document.querySelectorAll('.danger').length, 1);
  await click('.danger');
  assert.equal(document.activeElement?.textContent, 'Отмена');
  await click('.actions button');
  assert.deepEqual(calls, []);
  await click('.danger');
  await click('.danger');
  assert.ok(document.querySelector('[role=alert]'));
  assert.match(document.body.textContent!, /First/);
  await click('.danger');
  assert.deepEqual(calls, ['DELETE /api/games/own', 'DELETE /api/games/own']);
  assert.doesNotMatch(document.body.textContent!, /First/);
  assert.match(document.body.textContent!, /Second/);
  assert.equal(document.querySelector('.danger'), null);
});

test('world loading shows current stage and respects reduced motion', async (t) => {
  const { render } = mount(t);
  window.matchMedia = () =>
    ({ matches: true, addEventListener: noop, removeEventListener: noop }) as MediaQueryList;
  await render(<WorldLoading progress={30} />);
  assert.equal(document.querySelector('video'), null);
  assert.equal(document.querySelector('progress')?.value, 30);
  await render(<WorldLoading progress={75} />);
  assert.match(document.querySelector('[role=status]')!.textContent!, /Рисуем/);
});

test('creating a world opens play immediately and returning to the lobby removes world settings', async (t) => {
  const { render, click, install, press } = mount(t);
  // React DOM loads before JSDOM and uses its legacy input listener on autofocus.
  Object.assign(window.HTMLInputElement.prototype, { attachEvent: noop, detachEvent: noop });
  const owner = { id: 'player', login: 'fox' };
  const game = {
    id: 'created', name: 'Forest', owner, worldSeed: 42, generatorVersion: 3,
    createdAt: '', updatedAt: '',
  };
  function Play() {
    const navigate = useNavigate();
    return (
      <GameMenu game={game} onRenamed={noop} recipes={{status:'loading'}}
        resume={noop} exit={() => navigate('/lobby')} />
    );
  }
  install('fetch', async (url: string, init: RequestInit) => {
    if (url === '/api/auth/me') return Response.json(owner);
    assert.equal(url, '/api/games');
    assert.equal(init.method, 'POST');
    return Response.json(game);
  });
  await render(
    <MemoryRouter initialEntries={['/lobby']}>
      <SessionProvider>
        <Routes>
          <Route path="/lobby" element={<LobbyPage />} />
          <Route path="/play/created" element={<Play />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
  await click('.menu button');
  await click('.dialog-form button[type=submit]');
  assert.ok(document.querySelector('.game-menu'));
  assert.equal(document.activeElement?.textContent, 'Продолжить');
  await press('ArrowDown');
  await press('ArrowDown');
  await press('Enter');
  assert.equal(document.querySelector<HTMLInputElement>('.game-settings input')?.value, game.name);
  assert.equal(document.activeElement?.tagName, 'INPUT');
  await press('Tab', { shiftKey: true });
  assert.match(document.activeElement?.textContent ?? '', /Закрыть/);
  await press('Escape');
  assert.equal(document.querySelector('.game-settings'), null);
  assert.equal(document.activeElement?.textContent, 'Настройки игры');
  await press('ArrowDown');
  await press('Enter');
  assert.ok(document.querySelector('.menu'));
  assert.equal(document.querySelector('.game-menu'), null);
  assert.doesNotMatch(document.body.textContent!, /Настройки игры/);
  await click('.menu button');
  await press('Escape');
  assert.equal(document.activeElement?.textContent, 'Создать мир');
  assert.doesNotMatch(document.body.textContent!, /Настройки игры/);
});

test('game menu wraps focus, restores it after reading and resumes only on explicit action', async t => {
  const { render, press, click } = mount(t);
  Object.assign(window.HTMLInputElement.prototype, { attachEvent: noop, detachEvent: noop });
  const game = { id: 'a', name: 'Мир', owner: {id:'p',login:'fox'}, worldSeed: 1,
    generatorVersion: 3, createdAt: '', updatedAt: '' };
  let resumed = 0;
  await render(<>
    <style>{readFileSync('src/app/styles.css', 'utf8')}</style>
    <GameMenu game={game} onRenamed={noop} recipes={{status:'loading'}}
      resume={() => resumed++} exit={() => assert.fail('unexpected exit')} />
  </>);
  const buttons = () => Array.from(document.querySelectorAll<HTMLButtonElement>('.game-menu button'));
  assert.deepEqual(buttons().map(b => b.textContent), ['Продолжить', 'Журнал', 'Настройки игры', 'Выйти в лобби']);
  assert.equal(document.activeElement, buttons()[0]);
  await press('ArrowUp');
  assert.equal(document.activeElement, buttons()[3]);
  assert.equal(window.getComputedStyle(buttons()[3]).outline, 'none');
  await press('ArrowDown');
  assert.equal(document.activeElement, buttons()[0]);
  await press('Tab');
  await press('Enter');
  assert.ok(document.querySelector('.guide'));
  await press('Escape');
  assert.equal(document.activeElement, buttons()[1]);
  await press('KeyJ');
  assert.ok(document.querySelector('.guide'));
  await press('Escape');
  await press('Escape', {repeat:true});
  assert.equal(resumed, 0);
  await press('Escape');
  assert.equal(resumed, 1);
  await click('.game-menu button');
  assert.equal(resumed, 2);
  await act(async () => {
    document.querySelector('.modal-backdrop')!.dispatchEvent(new window.MouseEvent('mousedown', { bubbles:true }));
  });
  assert.equal(resumed, 3);
});

test('Q stows any held item without placing the selected torch, even from an empty slot', async t => {
  const { render, key } = mount(t);
  const changes: number[][] = [];
  const placed: number[] = [];
  const draw = (mainHand: string) => render(<InventoryModal
    view={{ status: 'ready', inventory: { capacity: 20, bagVersion: 9, mainHand, slots: [slot('torch')] } }}
    onPlace={item => placed.push(item.index)} onClose={noop}
    onEquip={async (index, version) => { changes.push([index, version]); }} />);
  await draw('torch');
  await key('KeyQ');
  await key('KeyQ', { repeat: true });
  await key('KeyQ', { ctrlKey: true });
  await key('ArrowRight');
  await draw('stone-pickaxe');
  await key('KeyQ');
  await draw('');
  await key('KeyQ');
  assert.deepEqual(changes, [[-1, 9], [-1, 9]]);
  assert.deepEqual(placed, []);
});

test('arrows reach the hand and return to the same column, including after a failed stow', async t => {
  const { render, key } = mount(t);
  const changes: number[] = [];
  await render(<InventoryModal onClose={noop} onPlace={noop}
    view={{status:'ready', inventory:{...bag, mainHand:'wood-axe', bagVersion: 3}}}
    onEquip={async index => { changes.push(index); return 'Нет места'; }} />);
  await key('ArrowRight');
  await key('ArrowUp');
  assert.equal(document.activeElement?.id, 'stow');
  await key('KeyE');
  assert.deepEqual(changes, [-1]);
  assert.equal(document.querySelector('[role=alert]')?.textContent, 'Нет места');
  await key('ArrowDown');
  assert.equal(document.activeElement?.getAttribute('aria-label'), '2. chest');
  await key('ArrowLeft');
  await key('Tab', {shiftKey:true});
  assert.equal(document.activeElement?.id, 'stow');
  await key('Enter');
  assert.deepEqual(changes, [-1, -1]);
});

test('torch grid and focused action buttons keep separate Enter and E actions', async t => {
  const { render, press } = mount(t);
  const actions: string[] = [];
  await render(<InventoryModal view={{status:'ready',inventory:{...bag,bagVersion:6,slots:[slot('torch')]}}}
    onPlace={() => actions.push('place')} onClose={() => actions.push('close')}
    onEquip={async () => { actions.push('equip'); }} />);
  await press('Enter');
  await press('KeyE');
  await press('Tab');
  await press('Tab');
  await press('Enter');
  await press('Tab');
  await press('Enter');
  assert.deepEqual(actions, ['place', 'equip', 'equip', 'close']);
});

test('craft categories, selection and close work by keyboard without accidental crafting', async t => {
  const {render, press, install} = mount(t);
  const actions: string[] = [];
  const recipes = ['chest','wood-axe'].map(slug => ({
    slug, result: {...slot(slug).item, quantity:1}, ingredients:[{...slot('wood').item,quantity:1}],
  }));
  install('fetch', async (_, init) => {
    actions.push(JSON.parse(init.body).recipe);
    return Response.json(bag);
  });
  await render(<CraftModal gameId="g" inventory={inventory} recipes={{status:'ready',recipes}}
    onInventory={noop} onClose={() => actions.push('close')} onRefreshInventory={noop} />);
  await press('Tab', {shiftKey:true});
  assert.equal(document.activeElement?.textContent,'Инструменты');
  await press('Enter');
  assert.match(document.activeElement?.textContent ?? '', /wood-axe/);
  await press('NumpadEnter');
  await press('Tab');
  await press('Tab');
  await press('Enter');
  assert.deepEqual(actions,['wood-axe','close']);
});

test('Tab can reach retry on chest read failure and skip empty cells after recovery', async t => {
  const {render, press, install} = mount(t);
  let fail = true;
  install('fetch',async () => fail ? Response.json({error:{message:'offline'}},{status:500}) : Response.json(bag));
  const target = {x:1,y:2};
  await render(<StorageModal game={{events:new EventEmitter()}} gameId="g" target={target}
    nearby={[target]} onBag={noop} onRefreshInventory={noop} close={noop}/>);
  await press('Tab');
  assert.equal(document.activeElement?.textContent, 'Повторить');
  fail = false;
  await press('Enter');
  assert.equal(document.querySelectorAll('.inventory-cell[tabindex="0"]').length,2);
  await press('Tab');
  assert.match(document.activeElement?.getAttribute('aria-label') ?? '', /Сундук/);
  await press('Tab', {shiftKey:true});
  assert.match(document.activeElement?.getAttribute('aria-label') ?? '', /Рюкзак/);
});

test('stow never sends a second request while equipment is pending', async t => {
  const {render, press} = mount(t);
  const calls: number[] = [];
  let finish!: () => void;
  const pending = new Promise<void>(resolve => { finish = resolve; });
  await render(<InventoryModal view={{status:'ready',inventory:{...bag,bagVersion:4,mainHand:'torch'}}}
    onPlace={noop} onClose={noop} onEquip={async index => { calls.push(index); await pending; }} />);
  await press('KeyQ');
  await press('KeyQ');
  assert.deepEqual(calls, [-1]);
  await act(async () => finish());
  await press('KeyQ');
  assert.deepEqual(calls, [-1, -1]);
});

test('guide stays readable during loading and errors, navigates recipes and branches history', async t => {
  const { render, press, click } = mount(t);
  // React DOM was imported before JSDOM and uses the legacy input event shim.
  Object.assign(window.HTMLInputElement.prototype, {attachEvent: noop, detachEvent: noop});
  let closed = 0;
  const close = () => closed++;
  await render(<Guide close={close} recipes={{status:'loading'}}/>);
  assert.equal(document.activeElement?.tagName,'INPUT');
  assert.match(document.body.textContent!, /Управление.*WASD.*Загрузка рецептов/s);
  await render(<Guide close={close} recipes={{status:'error', message:'Нет связи'}}/>);
  assert.match(document.body.textContent!, /Нет связи/);
  await render(<Guide close={close} recipes={{status:'ready',recipes:[]}}/>);
  assert.match(document.body.textContent!, /Список рецептов пуст/);
  const part = (slug: string, name: string) => ({slug, name, quantity:7, iconKey:slug, maxStack:42});
  const recipe = {slug:'chest',result:part('chest','Сундук'),ingredients:[part('wood','Древесина')]};
  await render(<Guide close={close} recipes={{status:'ready',recipes:[recipe]}}/>);
  await press('ArrowDown');
  await press('Enter');
  assert.equal(document.activeElement?.tagName,'ARTICLE');
  await click('article button');
  await press('ArrowLeft',{altKey:true});
  assert.equal(document.querySelector('h3')?.textContent, 'Первые шаги');
  await click('article button:nth-child(2)');
  assert.ok(document.querySelector('button[aria-label="Вперёд"]:disabled'));
  await act(async () => {
    const select = document.querySelector('select')!;
    select.value = 'Инвентарь';
    select.dispatchEvent(new window.Event('change',{bubbles:true}));
  });
  const chest = Array.from(document.querySelectorAll<HTMLButtonElement>('nav button'))
    .find(button => button.textContent === 'Сундук');
  assert.ok(chest);
  await act(async () => chest.click());
  assert.match(document.querySelector('article')!.textContent!, /42 шт.*Рецепт · 7 шт.*Древесина × 7/s);
  await click('article button');
  assert.match(document.querySelector('article')!.textContent!, /Используется для изготовленияСундук/);
  await press('Escape');
  assert.equal(closed,1);
});

test('hotbar assigns references without changing the bag, moves and clears bindings, isolates saves', async t => {
  const { render, press, click } = mount(t);
  const data = { ...bag, bagVersion: 4, mainHand: 'torch' };
  const original = structuredClone(data);
  function Screen({ game = 'one', player = 'a' }) {
    const hotbar = useHotbar(game, player);
    return <InventoryModal view={{ status: 'ready', inventory: data }} hotbar={hotbar}
      onClose={noop} onPlace={noop} />;
  }
  const names = () => Array.from(document.querySelectorAll('.hotbar button'), b => b.getAttribute('title'));
  await render(<Screen />);
  assert.deepEqual(names(), Array(10).fill('Пусто'));
  assert.equal(document.querySelector('.hotbar')!.textContent, '');
  await press('Digit1');
  await press('ArrowRight');
  await press('Digit0');
  assert.equal(names()[0], 'wood');
  assert.equal(names()[9], 'chest');
  await press('Numpad2');
  assert.equal(names()[9], 'Пусто');
  assert.equal(names()[1], 'chest');
  await press('Digit2');
  assert.equal(names()[1], 'Пусто');
  await press('ArrowUp');
  await press('Digit3');
  assert.equal(names()[2], 'Факел');
  await press('ArrowDown');
  await click('.hotbar button:last-child');
  assert.equal(names()[9], 'chest');
  await render(<Screen game="two" />);
  assert.ok(names().every(n => n === 'Пусто'));
  await render(<Screen player="b" />);
  assert.ok(names().every(n => n === 'Пусто'));
  await render(<Screen />);
  assert.equal(names()[9], 'chest');
  await click('.inventory-grid button:last-child');
  await press('Digit0');
  assert.equal(names()[9], 'Пусто');
  assert.deepEqual(data, original);
});

test('hotbar resolves current stacks and the hand, never a replacement occupying the old slot', () => {
  const torch = slot('torch', 9, 2);
  const chest = slot('chest', 0);
  const data = { ...bag, bagVersion: 8, slots: [chest, torch, slot('wood-axe', 11), slot('wood', 16)] };
  assert.deepEqual(quickAction(data, 'torch'), {kind: 'equip', index: 9});
  assert.deepEqual(quickAction(data, 'wood-axe'), {kind: 'equip', index: 11});
  for (const mainHand of ['torch', 'wood-axe']) {
    assert.deepEqual(quickAction({...data, mainHand, slots: []}, mainHand), {kind: 'equip', index: -1});
  }
  assert.deepEqual(quickAction(data, 'chest'), {kind: 'place', slot: chest});
  assert.deepEqual(quickAction(data, 'wood'), {kind: 'inspect', index: 16});
  assert.equal(quickAction(data, 'workbench'), undefined);
  assert.equal(quickAction(data, ''), undefined);
});

test('hotbar handles physical digits, ignores input, modifiers and repeats and removes its listener', async t => {
  const { render, press, key, click } = mount(t);
  const calls: number[] = [];
  Object.assign(window.HTMLInputElement.prototype, { attachEvent: noop, detachEvent: noop });
  await render(<><input /><Hotbar slots={Array(10).fill('wood')} bag={{...bag, bagVersion: 1}}
    activate={i => calls.push(i)} /></>);
  for (const n of '1234567890') await key('Digit' + n);
  await click('.hotbar button:last-child');
  for (const option of ['ctrlKey', 'metaKey', 'shiftKey', 'altKey', 'repeat', 'isComposing'])
    await key('Digit2', { [option]: true });
  document.querySelector('input')!.focus();
  await press('Digit3');
  await render(null);
  await key('Digit4');
  assert.deepEqual(calls, [0,1,2,3,4,5,6,7,8,9,9]);
});

import { TradeModal } from '../src/game/trade/TradeModal';
const woodLine={Slug:'wood',Icon:'wood',Name:'Древесина',Count:4};
const stoneLine={Slug:'stone',Icon:'stone',Name:'Камень',Count:6};
const tradeView={id:'session',name:'Ива',peer:'npc',revision:1};
test('barter invitations focus cancel, allow keyboard acceptance once, then Escape',async t=>{
 const {render,press}=mount(t);
 const actions:string[]=[];
 await render(<TradeModal trade={{...tradeView,invitation:true}} send={c=>actions.push(c.action)}/>);
 assert.ok(document.activeElement?.hasAttribute('data-entry'));
 await press('Tab');await press('Enter');await press('Enter');await press('Escape');
 assert.deepEqual(actions,['join','cancel']);
});
test('barter edits one side, removes zero and reviews a counter before settling',async t=>{
 const {render,click}=mount(t);
 const sent:unknown[]=[];
 const view={...tradeView,stock:[woodLine],goods:[stoneLine],needs:[woodLine],give:[woodLine],take:[stoneLine],agrees:false,counter:[{...stoneLine,Count:2}]};
 await render(<TradeModal trade={view} send={c=>sent.push(c)}/>);
 assert.ok(document.querySelector('.barter .primary:disabled'));
 assert.match(document.body.textContent!,/★ Древесина/);
 await click('.barter-body > button');
 assert.deepEqual(sent,[{action:'edit',give:{wood:4},take:{stone:2}}]);
 await render(<TradeModal trade={{...view,agrees:true,take:view.counter}} send={c=>sent.push(c)}/>);
 document.querySelectorAll('input')[1].value='0';
 await click('.baskets section:nth-child(2) button');
 assert.deepEqual(sent[1],{action:'edit',give:{wood:4},take:{}});
 await render(<TradeModal trade={{...view,agrees:true,take:[]}} send={c=>sent.push(c)}/>);
 assert.equal(document.querySelector('.primary')?.textContent,'Подарить');
 await click('.primary');await click('.primary');
 assert.deepEqual(sent.slice(2),[{action:'accept'}]);
});

test('conversation announcements are room scoped and clear both busy icons',t=>{
 const {install}=mount(t);
 let socket:any;
 const outgoing:string[]=[];
 install('WebSocket',class {
 static OPEN=1;readyState=1;
 constructor(){socket=this}
 send(s:string){outgoing.push(s)}
 close(){}
 });
 const busy:string[][]=[];
 const channel=openGameChannel({gameId:'g',selfId:'me',x:1,y:1,onPresence:noop,onMap:noop,onSubscribed:noop,onChest:noop,onTalking:ids=>busy.push(ids)});
 const deliver=(room:string,payload:string[])=>socket.onmessage({data:JSON.stringify({room,type:'talking',payload})});
 deliver('game:other',['a','b']);
 deliver('game:g',['a','human:2']);
 deliver('game:g',[]);
 assert.deepEqual(busy,[['a','human:2'],[]]);
 channel.housing('trade','a',0,0,{action:'accept',revision:3,id:'talk'});
 assert.deepEqual(JSON.parse(outgoing.at(-1)!).payload.command,{action:'accept',revision:3,id:'talk'});
 channel.close();
});
