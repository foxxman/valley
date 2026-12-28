import test, { type TestContext } from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { gameFetch, watchSession, endSession, canReconnect } from '../src/auth/gameSession';
import { craftRecipe, loadRecipes } from '../src/game/craft/api';
import { loadInventory, equip } from '../src/game/inventory/api';
import {
  gatherFlower,
  loadMap,
  loadPosition,
  lootRubble,
  placeItem,
  removeRoof,
  strikeTree,
  toggleDoor,
} from '../src/game/map/api';
import { readContainer, transfer } from '../src/game/storage/api';
import { createGame, deleteGame, findGame, listMyGames, renameGame } from '../src/games/api';

const player = { id: 'p', login: 'fox' };
const denied = () => Response.json({ error: { code: 'unauthorized' } }, { status: 401 });
const refreshPath = '/api/auth/refresh';

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

function setup(t: TestContext, fetcher: (url: string, init: RequestInit) => Promise<Response>) {
  const { window } = new JSDOM();
  const originals = { window: globalThis.window, document: globalThis.document, fetch: globalThis.fetch };
  Object.assign(globalThis, { window, document: window.document, fetch: fetcher });
  let expired = 0;
  const stop = watchSession(player.id, () => expired++);
  t.after(() => {
    stop();
    window.close();
    Object.assign(globalThis, originals);
  });
  return () => expired;
}

test('all game APIs replay one rejected request with identical JSON, method and fresh timeout', async (t) => {
  const calls: [string, RequestInit][] = [];
  const expired = setup(t, async (url, init) => {
    calls.push([url, init]);
    if (url === refreshPath) return Response.json(player);
    if (calls.length === 1) return denied();
    return Response.json({ slots: [], games: [], recipes: [], x: 1, y: 2 });
  });
  const tile = { x: 1, y: 2, kind: 'tree' };
  for (const act of [
    () => craftRecipe('g', 'campfire', tile),
    () => loadRecipes('g'),
    () => loadInventory('g'),
    () => equip('g', 3, 5),
    () => loadPosition('g'),
    () => loadMap('g', { cx: 1, cy: 2 }),
    () => gatherFlower('g', { ...tile, kind: 'berries' }),
    () => strikeTree('g', tile),
    () => toggleDoor('g', tile),
    () => lootRubble('g', 1, 2),
    () => removeRoof('g', 1, 2, 'a'),
    () => placeItem('g', { ...tile, slot: 1 }),
    () => readContainer('g', '1,2'),
    () =>
      transfer(
        'g',
        'bag',
        '1,2',
        {
          index: 1,
          quantity: 2,
          item: { id: 'wood', name: 'Wood', slug: 'wood', iconKey: '', description: '', maxStack: 99 },
        },
        1,
      ),
    () => createGame('world'),
    () => findGame('g'),
    () => renameGame('g', 'name'),
    () => listMyGames(),
    () => deleteGame('g'),
  ]) {
    calls.length = 0;
    await act();
    assert.equal(calls.length, 3);
    const [[url, first], [auth, renew], [again, replay]] = calls;
    assert.equal(auth, refreshPath);
    assert.equal(renew.method, 'POST');
    assert.equal(again, url);
    assert.equal(replay.credentials, 'include');
    assert.notEqual(first.signal, replay.signal);
    assert.deepEqual({ ...first, signal: null }, { ...replay, signal: null });
  }
  assert.equal(expired(), 0);
});

test('one rotation serves concurrent requests, new requests and late stale 401s', async (t) => {
  const gate = deferred<Response>();
  const late = deferred<Response>();
  const started = deferred<void>();
  let rotations = 0;
  const seen = new Map<string, number>();
  setup(t, async (url) => {
    if (url === refreshPath) {
      rotations++;
      started.resolve();
      return gate.promise;
    }
    const count = (seen.get(url) ?? 0) + 1;
    seen.set(url, count);
    if (count === 1 && url === 'late') return late.promise;
    if (count === 1 && url !== 'new') return denied();
    return Response.json(player);
  });
  const slow = gameFetch('late');
  const batch = Array.from({ length: 30 }, (_, i) => gameFetch(String(i)));
  await started.promise;
  const added = gameFetch('new');
  assert.equal(seen.has('new'), false);
  gate.resolve(Response.json(player));
  const results = await Promise.all([...batch, added]);
  late.resolve(denied());
  assert.ok((await slow).ok && results.every((r) => r.ok));
  assert.equal(rotations, 1);
  assert.equal(seen.get('new'), 1);
});

test('a failed refresh or second 401 ends the session once without a loop', async (t) => {
  for (const renewOK of [true, false])
    await t.test(String(renewOK), async (t) => {
      let calls = 0;
      const expired = setup(t, async (url) => {
        calls++;
        return url === refreshPath && renewOK ? Response.json(player) : denied();
      });
      assert.equal((await gameFetch('craft')).status, 401);
      assert.equal(expired(), 1);
      assert.equal(calls, renewOK ? 3 : 2);
    });
});

test('no mutation replay on transport errors, forbidden, conflicts or server failure', async (t) => {
  let calls = 0;
  const expired = setup(t, async (url) => {
    calls++;
    if (url === 'network') throw new TypeError('offline');
    if (url === refreshPath) return new Response(null, { status: 503 });
    return new Response(null, { status: Number(url) });
  });
  for (const code of [403, 409, 500]) assert.equal((await gameFetch(String(code))).status, code);
  await assert.rejects(gameFetch('network'));
  await assert.rejects(gameFetch('401'));
  assert.equal(calls, 6);
  assert.equal(expired(), 0);
});

test('logout wins over a pending refresh and suppresses the action', async (t) => {
  const renew = deferred<Response>();
  const started = deferred<void>();
  const calls: string[] = [];
  setup(t, async (url) => {
    calls.push(url);
    if (url === refreshPath) {
      started.resolve();
      return renew.promise;
    }
    return url === '/api/auth/logout' ? new Response(null, { status: 204 }) : denied();
  });
  const action = gameFetch('craft');
  await started.promise;
  const logout = endSession();
  renew.resolve(Response.json(player));
  await Promise.all([action, logout]);
  assert.deepEqual(calls, ['craft', refreshPath, '/api/auth/logout']);
});

test('no action replay under another player after refresh', async (t) => {
  let calls = 0;
  const expired = setup(t, async (url) => {
    calls++;
    return url === refreshPath ? Response.json({ id: 'other' }) : denied();
  });
  assert.equal((await gameFetch('craft')).status, 401);
  assert.equal(calls, 2);
  assert.equal(expired(), 1);
});

test('socket reconnect checks the current player and renews expired access', async (t) => {
  const calls: string[] = [];
  setup(t, async (url) => {
    calls.push(url);
    return calls.length === 1 ? denied() : Response.json(player);
  });
  assert.ok(await canReconnect(player.id));
  assert.deepEqual(calls, ['/api/auth/me', refreshPath, '/api/auth/me']);
});

test('a hidden tab waits for visibility, retries transient refresh failures, then resets its timer', async (t) => {
  let now = 100;
  t.mock.method(Date, 'now', () => now);
  let calls = 0;
  const expired = setup(t, async (url) => {
    assert.equal(url, refreshPath);
    calls++;
    if (calls === 1) throw new Error('offline');
    return Response.json(player);
  });
  let hidden = true;
  Object.defineProperty(document, 'hidden', { get: () => hidden });
  async function advance(ms: number) {
    now += ms;
    document.dispatchEvent(new window.Event('visibilitychange'));
    await new Promise((resolve) => setImmediate(resolve));
  }
  await advance(12 * 60_000);
  assert.equal(calls, 0);
  hidden = false;
  await advance(0);
  assert.equal(calls, 1);
  await advance(29_999);
  assert.equal(calls, 1);
  await advance(1);
  assert.equal(calls, 2);
  await advance(11 * 60_000);
  assert.equal(calls, 2);
  await advance(60_000);
  assert.equal(calls, 3);
  assert.equal(expired(), 0);
});

test('aborting one action during renewal does not replay it or cancel the other actions', async (t) => {
  const controller = new AbortController();
  const calls: string[] = [];
  setup(t, async (url) => {
    calls.push(url);
    if (url === refreshPath) {
      controller.abort();
      return Response.json(player);
    }
    return calls.length <= 2 ? denied() : Response.json({});
  });
  const [cancelled, other] = await Promise.allSettled([
    gameFetch('cancel', { signal: controller.signal }),
    gameFetch('other'),
  ]);
  assert.equal(cancelled.status, 'rejected');
  assert.equal(other.status, 'fulfilled');
  assert.deepEqual(calls, ['cancel', 'other', refreshPath, 'other']);
});
