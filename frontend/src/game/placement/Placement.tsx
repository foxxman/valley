import { useEffect, useRef, useState } from 'react';
import type Phaser from 'phaser';
import type { InventorySlot } from '../inventory/types';
import { itemIconUrl } from '../inventory/icons';
import { placeItem, type Gathered } from '../map/api';
import { moveIndex, placementBridge, placementChanged, side, type placementCells } from './rules';

export type PlacementBridge = {
  read: () => {
    cells: ReturnType<typeof placementCells>;
    left: number;
    top: number;
    size: number;
  };
  apply: (result: Gathered) => void;
};

type Props = { game: Phaser.Game; gameId: string; slot: InventorySlot; close: () => void };

export function Placement({ game, gameId, slot, close }: Props) {
  const bridge: PlacementBridge = game.registry.get(placementBridge);
  const [board, setBoard] = useState(bridge.read);
  const [selected, select] = useState(() => {
    const below = Math.floor(board.cells.length / 2) + side;
    return board.cells[below].free ? below : Math.max(0, board.cells.findIndex(c => c.free));
  });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const alive = useRef(true);
  const target = board.cells[selected];

  useEffect(() => {
    alive.current = true;
    const refresh = () => setBoard(bridge.read());
    game.events.on(placementChanged, refresh);
    game.scale.on('resize', refresh);
    refresh();
    return () => {
      alive.current = false;
      game.events.off(placementChanged, refresh);
      game.scale.off('resize', refresh);
    };
  }, [game, bridge]);

  function choose(index: number) {
    if (pending.current) return;
    select(index);
    setError('');
  }

  async function confirm() {
    if (!target.free || pending.current) return;
    pending.current = true;
    setBusy(true);
    const result = await placeItem(gameId, { x: target.x, y: target.y, slot: slot.index, kind: slot.item.slug });
    if (!alive.current) return;
    if (result.ok) {
      bridge.apply(result.data);
      close();
    } else {
      setError(result.code === 'unknown' ? 'Нет ответа. Проверьте рюкзак после повторного входа' : result.message);
      pending.current = false;
      setBusy(false);
    }
  }

  useEffect(() => {
    function handle(event: KeyboardEvent) {
      const code = event.code;
      if (code.startsWith('Arrow')) choose(moveIndex(selected, code, board.cells.length, side));
      else if (code === 'Escape') {
        if (!pending.current) close();
      } else if (code === 'KeyE' || code === 'Enter') {
        if (!event.repeat) void confirm();
      } else return;
      event.preventDefault();
      event.stopImmediatePropagation();
    }
    window.addEventListener('keydown', handle, true);
    return () => window.removeEventListener('keydown', handle, true);
  });

  return (
    <div className="placement" role="dialog" aria-label={`Размещение · ${slot.item.name}`}>
      <div className="placement-grid" style={{ left: board.left, top: board.top,
        gridTemplateColumns: `repeat(${side}, ${board.size}px)`, gridAutoRows: board.size }}>
        {board.cells.map(({ x, y, free }, i) =>
          <button type="button" key={i} aria-label={`${x}, ${y} · ${free ? 'свободно' : 'занято'}`}
            aria-pressed={selected === i} className={free ? 'free' : 'blocked'}
            onClick={() => choose(i)}>
            {selected === i && free && <img src={itemIconUrl(slot.item.iconKey)} alt="" />}
            {!free && i !== Math.floor(board.cells.length / 2) && '×'}
          </button>)}
      </div>
      <div className="placement-hud">
        <strong>{slot.item.name} · {target.x}, {target.y}</strong>
        <span role="status">{busy ? 'Установка…' : error || (!target.free ? 'Клетка занята' : 'Выберите клетку стрелками или мышью')}</span>
        <div className="actions">
          <button type="button" disabled={busy || !target.free} onClick={confirm}>Разместить · E</button>
          <button type="button" disabled={busy} onClick={close}>Отмена · Esc</button>
        </div>
      </div>
    </div>
  );
}
