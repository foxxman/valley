import { Hotbar, quickAction, useHotbar } from './inventory/Hotbar';
import { PersonCard } from './npc/PersonCard';
import type { Human } from './npc/snapshot';
import { VitalsHud } from './ui/VitalsHud';
import type { Vitals } from './ui/vitals';
import { Backdrop, WorldLoading } from '../app/Backdrop';
import type Phaser from 'phaser';
import { useLayoutEffect, useEffect, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { useSession } from '../auth/session';
import { findGame } from '../games/api';
import { Guide } from './guide/Guide';
import { guideOpen, isPlayPaused, settingsOpen } from './ui/pause';
import { GameSettings } from '../games/GameSettings';
import type { Game } from '../games/types';
import { useInventory } from './inventory/useInventory';
import { equip } from './inventory/api';
import { InventoryModal } from './inventory/InventoryModal';
import { inventoryOpenKey } from './inventory/open';
import { StorageModal } from './storage/StorageModal';
import { storageOpen } from './storage/rules';
import { watchInteractions } from './storage/interaction';
import { Placement } from './placement/Placement';
import { placementKey, placementBridge } from './placement/rules';
import type { InventorySlot } from './inventory/types';
import { loadRecipes } from './craft/api';
import { CraftModal, type RecipeView } from './craft/CraftModal';
import { craftOpenKey } from './craft/open';
import { centerOf } from './map/window';
import type { Position } from './map/position';
import { loadMap, loadPosition } from './map/api';
import type { MapCell } from './map/types';
import { supportsGenerator } from './world/version';
import { mountGame } from './mountGame';

type JournalState =
  | { gameId: string; status: 'loading' }
  | { gameId: string; status: 'error'; message: string }
  | { gameId: string; status: 'ready'; position: Position; revision?: number; cells: MapCell[] };

export function GamePage() {
  const { gameId = '' } = useParams();
  const navigate = useNavigate();
  const { player } = useSession();
  const hostRef = useRef<HTMLDivElement>(null);
  const [reading, setReading] = useState(false);
  function openGuide() {
    const registry = gameRef.current?.registry;
    if (!registry || isPlayPaused(registry)) return;
    registry.set(guideOpen, true);
    setReading(true);
  }
  const [person,setPerson] = useState<Human>();
  const closePerson=()=>{gameRef.current?.registry.set('personOpen',false);setPerson(undefined)};
  const [vitals, setVitals] = useState<Vitals>();
  const gameRef = useRef<Phaser.Game | null>(null);
  const inventoryOpenRef = useRef(false);
  const craftOpenRef = useRef(false);
  const toggleInventoryRef = useRef<() => void>(() => {});
  const closeInventoryRef = useRef<() => void>(() => {});
  const toggleCraftRef = useRef<(station?: Position) => void>(() => {});
  const closeCraftRef = useRef<() => void>(() => {});
  const [game, setGame] = useState<Game | null>(null);
  const [error, setError] = useState('');
  const [progress, setProgress] = useState(10);
  const [loading, setLoading] = useState(true);
  const [storage, setStorage] = useState<{target: Position; nearby: Position[]} | null>(null);
  const [placing, setPlacing] = useState<InventorySlot | null>(null);
  const [inventoryOpen, setInventoryOpen] = useState(false);
  const [station, setStation] = useState<Position>();
  const [craftOpen, setCraftOpen] = useState(false);
  const { inventory, replaceInventory, refreshInventory } = useInventory(game?.id, player?.id);
  const hotbar = useHotbar(game?.id, player?.id);
  const [initialIndex, setInitialIndex] = useState(0);
  const [quickError, setQuickError] = useState('');
  const equipping = useRef(false);
  useEffect(() => {
    if (!quickError) return;
    const id = window.setTimeout(() => setQuickError(''), 3500);
    return () => window.clearTimeout(id);
  }, [quickError]);
  const [recipes, setRecipes] = useState<RecipeView>({ status: 'loading' });
  const [journal, setJournal] = useState<JournalState>({ gameId: '', status: 'loading' });

  toggleInventoryRef.current = () => {
    const next = !inventoryOpenRef.current;
    inventoryOpenRef.current = next;
    if (next) {
      setInitialIndex(0);
      craftOpenRef.current = false;
      setCraftOpen(false);
      gameRef.current?.registry.set(craftOpenKey, false);
    }
    gameRef.current?.registry.set(inventoryOpenKey, next);
    setInventoryOpen(next);
  };
  closeInventoryRef.current = () => {
    if (!inventoryOpenRef.current) {
      return;
    }
    inventoryOpenRef.current = false;
    gameRef.current?.registry.set(inventoryOpenKey, false);
    setInventoryOpen(false);
  };
  toggleCraftRef.current = (target) => {
    setStation(target);
    const next = !craftOpenRef.current;
    craftOpenRef.current = next;
    if (next) {
      inventoryOpenRef.current = false;
      setInventoryOpen(false);
      gameRef.current?.registry.set(inventoryOpenKey, false);
    }
    gameRef.current?.registry.set(craftOpenKey, next);
    setCraftOpen(next);
  };
  closeCraftRef.current = () => {
    if (!craftOpenRef.current) {
      return;
    }
    craftOpenRef.current = false;
    gameRef.current?.registry.set(craftOpenKey, false);
    setCraftOpen(false);
  };
  useLayoutEffect(() => {
    const runtime = gameRef.current;
    if (!runtime || (!storage && !craftOpen)) return;
    return watchInteractions(runtime.events, craftOpen ? station : undefined, storage?.nearby ?? [],
      () => closeCraftRef.current(),
      () => {
        runtime.registry.set(storageOpen, false);
        setStorage(null);
      });
  }, [storage, station, craftOpen]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setProgress(10);
    findGame(gameId).then((result) => {
      if (cancelled) {
        return;
      }
      if (!result.ok) {
        setGame(null);
        setError(result.message);
      } else if (!supportsGenerator(result.data.generatorVersion)) {
        setGame(null);
        setError('Версия мира не поддерживается. Обновите клиент игры.');
      } else {
        setProgress(30);
        setGame(result.data);
        setError('');
      }
      setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, [gameId, player?.id]);

  useEffect(() => {
    if (!game || !player) {
      return;
    }
    let cancelled = false;
    setRecipes({ status: 'loading' });
    loadRecipes(game.id).then((result) => {
      if (cancelled) {
        return;
      }
      if (!result.ok) {
        setRecipes({ status: 'error', message: result.message });
        return;
      }
      setRecipes({ status: 'ready', recipes: result.data });
    });
    return () => {
      cancelled = true;
    };
  }, [game?.id, player?.id]);

  useEffect(() => {
    if (!game) {
      return;
    }
    let cancelled = false;
    const gameId = game.id;
    loadPosition(gameId).then(async (position) => {
      if (cancelled) return;
      if (!position.ok) {
        setJournal({ gameId, status: 'error', message: position.message });
        return;
      }
      setProgress(50);
      const result = await loadMap(gameId, centerOf(position.data));
      if (cancelled) {
        return;
      }
      if (!result.ok) {
        setJournal({ gameId, status: 'error', message: result.message });
        return;
      }
      setJournal({ gameId, status: 'ready', position: position.data, revision: result.data.revision, cells: result.data.cells ?? [] });
    });
    return () => {
      cancelled = true;
    };
  }, [game?.id]);

  const journalForGame: JournalState =
    journal.gameId === game?.id ? journal : { gameId: game?.id ?? '', status: 'loading' };
  const mapCells = journalForGame.status === 'ready' ? journalForGame.cells : null;
  const spawn = journalForGame.status === 'ready' ? journalForGame.position : null;
  const mapRevision = journalForGame.status === 'ready' ? journalForGame.revision : undefined;
  const mapError = journalForGame.status === 'error' ? journalForGame.message : '';

  useEffect(() => {
    const parent = hostRef.current;
    if (!parent || !game || !player || !mapCells || !spawn) {
      return;
    }
    inventoryOpenRef.current = false;
    craftOpenRef.current = false;
    setInventoryOpen(false);
    setCraftOpen(false);
    setStorage(null);
    setPlacing(null);
    setReading(false);
    setPerson(undefined);
    setVitals(undefined);
    setProgress(65);
    const world = mountGame(parent, {
      onProgress: setProgress,
      onGuide: openGuide,
      onPerson:setPerson,
      onVitals: setVitals,
      gameId: game.id,
      worldSeed: game.worldSeed,
      generatorVersion: game.generatorVersion,
      playerId: player.id,
      login: player.login,
      spawn,
      cells: mapCells,
      mapRevision,
      onRefreshInventory: refreshInventory,
      onOpenChest: (target, nearby) => setStorage({target, nearby}),
      onToggleInventory: () => toggleInventoryRef.current(),
      onToggleCraft: target => toggleCraftRef.current(target),
      onInventory: replaceInventory,
    });
    gameRef.current = world;
    return () => {
      inventoryOpenRef.current = false;
      craftOpenRef.current = false;
      gameRef.current = null;
      world.destroy(true);
    };
  }, [game?.id, game?.worldSeed, player?.id, player?.login, mapCells, spawn, mapRevision, replaceInventory, refreshInventory]);

  useEffect(() => {
    gameRef.current?.registry.set('hasDrySheaf', inventory.status === 'ready' &&
      inventory.inventory.slots.some(slot => slot.item.slug === 'dry-sheaf'));
    gameRef.current?.registry.set('mainHand', inventory.status === 'ready' ? inventory.inventory.mainHand ?? '' : '');
  }, [inventory, game?.id, game?.worldSeed, player?.id, player?.login, mapCells, spawn, mapRevision]);

  if (loading || (game && !mapCells && !mapError)) {
    return <WorldLoading progress={progress} />;
  }

  if (error || mapError || !game || !player) {
    return (
      <main className="screen">
        <Backdrop />
        <section className="panel">
          <p className="form-error" role="alert">
            {error || mapError || 'Игра не найдена'}
          </p>
          <button type="button" onClick={() => navigate('/lobby')}>
            В лобби
          </button>
        </section>
      </main>
    );
  }

  const worldId = game.id;
  async function changeHand(index: number, version: number) {
    if (equipping.current) return;
    equipping.current = true;
    try {
      const result = await equip(worldId, index, version);
      if (result.ok) replaceInventory(result.data);
      else {
        void refreshInventory();
        return result.message;
      }
    } finally {
      equipping.current = false;
    }
  }

  function place(slot: InventorySlot) {
    const runtime = gameRef.current;
    if (!runtime?.registry.get(placementBridge)) return;
    runtime.registry.set(placementKey, true);
    closeInventoryRef.current();
    setPlacing(slot);
  }

  async function activate(index: number) {
    const runtime = gameRef.current;
    if (!runtime || isPlayPaused(runtime.registry) || equipping.current || inventory.status !== 'ready') return;
    const bag = inventory.inventory;
    const action = quickAction(bag, hotbar.slots[index]);
    if (!action) return;
    setQuickError('');
    if (action.kind === 'equip') {
      const message = await changeHand(action.index, bag.bagVersion);
      if (message && runtime === gameRef.current) setQuickError(message);
    } else if (action.kind === 'place') {
      place(action.slot);
    } else {
      toggleInventoryRef.current();
      setInitialIndex(action.index);
    }
  }

  return (
    <div className="game-page">
      {progress < 100 && <WorldLoading progress={progress} />}
      <div ref={hostRef} className="game-host" />
      {person && <PersonCard npc={person} close={closePerson} invite={()=>{
        gameRef.current?.events.emit('offerHome',person.id);closePerson();
      }}/>}
      {progress === 100 && !reading && !person && vitals && !placing && !inventoryOpen && !craftOpen && !storage &&
        <VitalsHud v={vitals} act={kind => gameRef.current?.events.emit('restRequest',kind)} />}
      {reading && <Guide recipes={recipes} close={() => {
        gameRef.current?.registry.set(guideOpen, false);
        setReading(false);
      }} />}
      <div className="corner-stack" inert={reading || !!person || progress < 100 || !!storage || inventoryOpen || craftOpen || !!placing}>
        <button type="button" title="Полевой журнал (J)" aria-keyshortcuts="J" onClick={openGuide}>Журнал</button>
        <GameSettings game={game} onRenamed={setGame}
          onOpenChange={open => gameRef.current?.registry.set(settingsOpen, open)} />
        <button type="button" className="game-exit" onClick={() => navigate('/lobby')}>
          В лобби
        </button>
      </div>
      {storage && gameRef.current && <StorageModal game={gameRef.current} gameId={game.id}
        target={storage.target} nearby={storage.nearby} onBag={replaceInventory}
        inventory={inventory.status === 'ready' ? inventory.inventory : undefined} onRefreshInventory={refreshInventory}
        close={() => {
          gameRef.current?.registry.set(storageOpen, false);
          setStorage(null);
        }} />}
      {progress === 100 && !reading && !person && !placing && !inventoryOpen && !craftOpen && !storage &&
        inventory.status === 'ready' && <div className="quick-access">
          {quickError && <small role="alert">{quickError}</small>}
          <Hotbar slots={hotbar.slots} bag={inventory.inventory} activate={activate} />
        </div>}
      {inventoryOpen && <InventoryModal view={inventory} hotbar={hotbar} initialIndex={initialIndex}
        onEquip={changeHand} onClose={() => closeInventoryRef.current()} onPlace={place} />}
      {placing && gameRef.current && <Placement game={gameRef.current} gameId={game.id} slot={placing}
        available={inventory.status === 'ready' ? inventory.inventory.slots.reduce((n,s) =>
          n + (s.item.slug === placing.item.slug ? s.quantity : 0), 0) : placing.quantity}
        close={() => {
          gameRef.current?.registry.set(placementKey, false);
          setPlacing(null);
        }} />}
      {craftOpen ? (
        <CraftModal
          gameId={game.id}
          station={station}
          recipes={recipes}
          inventory={inventory}
          onClose={() => closeCraftRef.current()}
          onInventory={replaceInventory}
          onRefreshInventory={refreshInventory}
        />
      ) : null}
    </div>
  );
}
