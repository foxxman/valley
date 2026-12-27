import { modified, useDialogFocus } from '../ui/dialogFocus';
import type Phaser from 'phaser';
import { useCallback, useEffect, useRef, useState } from 'react';
import { itemIconUrl } from '../inventory/icons';
import type { Inventory } from '../inventory/types';
import type { Position } from '../map/position';
import { readContainer, transfer } from './api';
import { availableSpace, chestID, moveStorageSelection, storageChanged } from './rules';

type Props = {
  game: Phaser.Game;
  gameId: string;
  target: Position;
  nearby: Position[];
  onBag: (bag: Inventory) => void;
  onRefreshInventory: () => void;
  inventory?: Inventory;
  close: () => void;
};

const message = (error: unknown) => error instanceof Error && error.name === 'Error'
  ? error.message : 'Не удалось связаться с сервером';

export function StorageModal({ game, gameId, target, nearby, onBag, onRefreshInventory, inventory, close }: Props) {
  const dialog = useDialogFocus<HTMLElement>();
  const right = chestID(target);
  const [left, setLeft] = useState('bag');
  const [containers, setViews] = useState<Inventory[]>([]);
  const views = left === 'bag' && inventory && containers[0] && inventory.bagVersion > containers[0].bagVersion
    ? [inventory, containers[1]] : containers;
  const [panel, setPanel] = useState(0);
  const [index, setIndex] = useState(0);
  const [notice, setNotice] = useState('');
  const [failed, setFailed] = useState('');
  const [busy, setBusy] = useState(false);
  const writing = useRef(false);
  const alive = useRef(false);
  const generation = useRef(0);
  const other = 1 - panel;
  const slot = views[panel]?.slots.find(s => s.index === index);
  const room = slot && views[other] ? availableSpace(views[other], slot) : 0;
  const alternatives = nearby.map(chestID).filter(key => key !== right);

  // An older read may finish after a notification or a container switch.
  const refresh = useCallback(async () => {
    const token = ++generation.current;
    try {
      const pair = await Promise.all([readContainer(gameId, left), readContainer(gameId, right)]);
      if (token !== generation.current) return;
      setViews(pair);
      if (left === 'bag') onBag(pair[0]);
      setFailed('');
    } catch (error) {
      if (token === generation.current) setFailed(message(error));
    }
  }, [gameId, left, right, onBag]);

  useEffect(() => {
    alive.current = true;
    const changed = (key?: string) => {
      if (!key || key === left || key === right) void refresh();
    };
    game.events.on(storageChanged, changed);
    void refresh();
    return () => {
      alive.current = false;
      generation.current++;
      game.events.off(storageChanged, changed);
    };
  }, [game, left, right, refresh]);

  useEffect(() => {
    if (views.length) dialog.current?.querySelector<HTMLButtonElement>('[aria-pressed=true]')?.focus();
  }, [dialog, panel, index, views.length]);

  function choose(side: number, cell: number) {
    if (writing.current) return;
    setPanel(side);
    setIndex(cell);
    setNotice('');
  }

  function switchLeft(key: string) {
    if (writing.current || left === key) return;
    generation.current++;
    setLeft(key);
    setViews([]);
    setFailed('');
    choose(0, 0);
  }

  async function move(count: number) {
    if (writing.current || !slot || failed || count < 1 || count > room) return;
    writing.current = true;
    generation.current++;
    setBusy(true);
    setNotice('');
    const keys = [left, right];
    try {
      const result = await transfer(gameId, keys[panel], keys[other], slot, count);
      // An incoming collapse can unmount this dialog after commit.
      if (result.bag) onBag(result.bag);
    } catch (error) {
      if (keys.includes('bag')) onRefreshInventory();
      if (alive.current) setNotice(message(error));
    } finally {
      if (alive.current) await refresh();
      writing.current = false;
      if (alive.current) setBusy(false);
    }
  }

  useEffect(() => {
    function key(event: KeyboardEvent) {
      if (modified(event)) return;
      const code = event.code;
      if (code === 'Escape') {
        if (!writing.current) close();
      } else if (event.target instanceof HTMLSelectElement) return;
      else if (code === 'KeyQ' && alternatives.length) {
        if (!event.repeat) switchLeft(alternatives[alternatives.indexOf(left) + 1] ?? 'bag');
      } else if (code.startsWith('Arrow')) {
        const next = moveStorageSelection(panel, index, code, views);
        choose(next.panel, next.index);
      } else if (code === 'KeyE') {
        if (!event.repeat && slot) void move(event.shiftKey ? 1 : slot.quantity);
      } else return;
      event.preventDefault();
      event.stopImmediatePropagation();
    }
    window.addEventListener('keydown', key, true);
    return () => window.removeEventListener('keydown', key, true);
  });

  const direction = panel === 0 ? '→' : '←';
  return (
    <div className="modal-backdrop" onMouseDown={() => { if (!writing.current) close(); }}>
      <section ref={dialog} className="panel storage-panel" role="dialog" aria-modal="true" aria-label="Общий сундук"
        onMouseDown={e => e.stopPropagation()}>
        <header><h2>Общий сундук</h2><button disabled={busy} onClick={close}>Закрыть · Esc</button></header>
        <div className="storage-pair">
          {[left, right].map((name, side) => {
            const view = views[side];
            const occupied = new Map(view?.slots.map(s => [s.index, s]));
            const title = name === 'bag' ? 'Рюкзак' : 'Сундук · ' + name;
            return <section key={name} className={panel === side ? 'active' : ''}>
              <header>
                {side === 0 && alternatives.length > 0
                  ? <select aria-label="Левое хранилище" value={left} disabled={busy}
                    onKeyDown={event => event.stopPropagation()}
                    onChange={e => switchLeft(e.target.value)}>
                    <option value="bag">Рюкзак</option>
                    {alternatives.map(key => <option key={key} value={key}>Сундук · {key}</option>)}
                  </select> : <strong>{title}</strong>}
                {side === 0 && alternatives.length > 0 && <small>Q · сменить</small>}
                <small>{view && `${occupied.size} / ${view.capacity}`}</small>
              </header>
              <div className="inventory-grid">
                {Array.from({length: view?.capacity ?? 0}, (_, i) => {
                  const entry = occupied.get(i);
                  const label = entry ? `${entry.item.name} × ${entry.quantity}` : 'Пусто';
                  return <button type="button" key={i} className="inventory-cell" title={label}
                    tabIndex={i === index ? 0 : -1}
                    onFocus={() => { if (panel !== side && i === index) choose(side, i); }}
                    aria-label={`${title}, ${i + 1}. ${label}`} aria-pressed={panel === side && index === i}
                    onClick={() => choose(side, i)}>
                    {entry && <img src={itemIconUrl(entry.item.iconKey)} alt="" />}
                    {entry && entry.quantity > 1 && <span className="inventory-count">{entry.quantity}</span>}
                  </button>;
                })}
              </div>
            </section>;
          })}
        </div>
        <div className="storage-footer">
          <div role="status">
            <strong>{slot ? `${slot.item.name} × ${slot.quantity}` : views.length ? 'Выберите предмет' : 'Загрузка…'}</strong>
            <small>{failed || notice || (busy ? 'Перенос…' : slot && room < slot.quantity
              ? room ? 'Хватит места только для части стопки' : 'Нет места в другом хранилище'
              : 'Стрелки — выбор · Tab / Shift+Tab — панели и кнопки')}</small>
          </div>
          <div className="actions">
            {failed ? <button onClick={() => void refresh()}>Повторить</button> : <>
              <button disabled={!slot || busy || room < slot.quantity} onClick={() => slot && void move(slot.quantity)}>
                {slot && slot.quantity > 1 ? 'Всю стопку' : 'Перенести'} {direction} · E
              </button>
              {slot && slot.quantity > 1 &&
                <button disabled={busy || !room} onClick={() => void move(1)}>По одному · Shift+E</button>}
            </>}
          </div>
        </div>
      </section>
    </div>
  );
}
