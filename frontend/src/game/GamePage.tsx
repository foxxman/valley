import type Phaser from 'phaser';
import { useEffect, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { useSession } from '../auth/session';
import { findGame } from '../games/api';
import { GameSettings } from '../games/GameSettings';
import { useGameSelection } from '../games/selection';
import type { Game } from '../games/types';
import { loadInventory } from './inventory/api';
import { InventoryModal, type InventoryView } from './inventory/InventoryModal';
import { inventoryOpenKey } from './inventory/open';
import type { Inventory } from './inventory/types';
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
  | { gameId: string; status: 'ready'; position: Position; cells: MapCell[] };

export function GamePage() {
  const { gameId = '' } = useParams();
  const navigate = useNavigate();
  const { player } = useSession();
  const { select } = useGameSelection();
  const hostRef = useRef<HTMLDivElement>(null);
  const gameRef = useRef<Phaser.Game | null>(null);
  const inventoryOpenRef = useRef(false);
  const craftOpenRef = useRef(false);
  const toggleInventoryRef = useRef<() => void>(() => {});
  const closeInventoryRef = useRef<() => void>(() => {});
  const toggleCraftRef = useRef<() => void>(() => {});
  const closeCraftRef = useRef<() => void>(() => {});
  const replaceInventoryRef = useRef<(inventory: Inventory) => void>(() => {});
  const [game, setGame] = useState<Game | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);
  const [inventoryOpen, setInventoryOpen] = useState(false);
  const [craftOpen, setCraftOpen] = useState(false);
  const [inventory, setInventory] = useState<InventoryView>({ status: 'loading' });
  const [recipes, setRecipes] = useState<RecipeView>({ status: 'loading' });
  const [journal, setJournal] = useState<JournalState>({ gameId: '', status: 'loading' });

  toggleInventoryRef.current = () => {
    const next = !inventoryOpenRef.current;
    inventoryOpenRef.current = next;
    if (next) {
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
  toggleCraftRef.current = () => {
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
  replaceInventoryRef.current = (next) => {
    setInventory({
      status: 'ready',
      inventory: { capacity: next.capacity, slots: next.slots ?? [] },
    });
  };

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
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
        setGame(result.data);
        setError('');
        if (player?.id === result.data.owner.id) {
          select(result.data);
        }
      }
      setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, [gameId, player?.id, select]);

  useEffect(() => {
    if (!game || !player) {
      return;
    }
    let cancelled = false;
    setInventory({ status: 'loading' });
    loadInventory(game.id).then((result) => {
      if (cancelled) {
        return;
      }
      if (!result.ok) {
        setInventory({ status: 'error', message: result.message });
        return;
      }
      setInventory({
        status: 'ready',
        inventory: { ...result.data, slots: result.data.slots ?? [] },
      });
    });
    return () => {
      cancelled = true;
    };
  }, [game?.id, player?.id]);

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
      const result = await loadMap(gameId, centerOf(position.data));
      if (cancelled) {
        return;
      }
      if (!result.ok) {
        setJournal({ gameId, status: 'error', message: result.message });
        return;
      }
      setJournal({ gameId, status: 'ready', position: position.data, cells: result.data.cells ?? [] });
    });
    return () => {
      cancelled = true;
    };
  }, [game?.id]);

  const journalForGame: JournalState =
    journal.gameId === game?.id ? journal : { gameId: game?.id ?? '', status: 'loading' };
  const mapCells = journalForGame.status === 'ready' ? journalForGame.cells : null;
  const spawn = journalForGame.status === 'ready' ? journalForGame.position : null;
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
    const world = mountGame(parent, {
      gameId: game.id,
      worldSeed: game.worldSeed,
      playerId: player.id,
      login: player.login,
      spawn,
      cells: mapCells,
      onToggleInventory: () => toggleInventoryRef.current(),
      onCloseInventory: () => closeInventoryRef.current(),
      onToggleCraft: () => toggleCraftRef.current(),
      onCloseCraft: () => closeCraftRef.current(),
      onInventory: (next) => replaceInventoryRef.current(next),
    });
    gameRef.current = world;
    return () => {
      inventoryOpenRef.current = false;
      craftOpenRef.current = false;
      gameRef.current = null;
      world.destroy(true);
    };
  }, [game?.id, game?.worldSeed, player?.id, player?.login, mapCells, spawn]);

  if (loading || (game && !mapCells && !mapError)) {
    return (
      <main className="screen">
        <p>Загрузка игры…</p>
      </main>
    );
  }

  if (error || mapError || !game || !player) {
    return (
      <main className="screen">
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

  return (
    <div className="game-page">
      <div ref={hostRef} className="game-host" />
      <div className="corner-stack">
        <GameSettings
          game={game}
          onRenamed={(next) => {
            setGame(next);
            select(next);
          }}
        />
        <button type="button" className="game-exit" onClick={() => navigate('/lobby')}>
          В лобби
        </button>
      </div>
      {inventoryOpen ? <InventoryModal view={inventory} onClose={() => closeInventoryRef.current()} /> : null}
      {craftOpen ? (
        <CraftModal
          gameId={game.id}
          recipes={recipes}
          inventory={inventory}
          onClose={() => closeCraftRef.current()}
          onInventory={(next) => replaceInventoryRef.current(next)}
        />
      ) : null}
    </div>
  );
}
