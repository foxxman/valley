import { useEffect, useState } from 'react';
import { heldItem } from '../visual/heldItems';
import { isPlaceable } from '../world/features';
import { moveIndex } from '../placement/rules';
import { itemIconUrl } from './icons';
import type { Inventory, InventorySlot } from './types';

export type InventoryView =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'ready'; inventory: Inventory };

type InventoryModalProps = {
  view: InventoryView;
  onClose: () => void;
  onEquip?: (index: number, version: number) => Promise<string | undefined>;
  onPlace: (slot: InventorySlot) => void;
};

export function InventoryModal({ view, onClose, onPlace, onEquip }: InventoryModalProps) {
  const inventory = view.status === 'ready' ? view.inventory : null;
  const [selected, select] = useState(0);
  const [menu, showMenu] = useState(false);
  const occupied = new Map(inventory?.slots.map(slot => [slot.index, slot]));
  const current = occupied.get(selected);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const hand = heldItem(inventory?.mainHand);
  const tool = heldItem(current?.item.slug);
  async function change(index: number) {
    if (!inventory || busy || !onEquip) return;
    setBusy(true);
    setError('');
    try { setError(await onEquip(index, inventory.bagVersion) ?? ''); }
    finally { setBusy(false); }
  }
  const canPlace = current && isPlaceable(current.item.slug);

  useEffect(() => {
    function handle(event: KeyboardEvent) {
      const code = event.code;
      if (code === 'Escape' && menu) {
        showMenu(false);
      } else if (code.startsWith('Arrow')) {
        if (!menu && inventory) select(moveIndex(selected, code, inventory.capacity, 5));
      } else if (code === 'KeyE' || code === 'Enter') {
        if (!event.repeat && code === 'Enter' && canPlace && tool && document.activeElement?.id !== 'stow') {
          if (!busy) onPlace(current);
        } else if (!event.repeat && (tool || (hand && document.activeElement?.id === 'stow'))) {
          void change(document.activeElement?.id === 'stow' ? -1 : selected);
        } else if (canPlace && !event.repeat) {
          if (menu) onPlace(current);
          else showMenu(true);
        }
      } else return;
      event.preventDefault();
      event.stopImmediatePropagation();
    }
    window.addEventListener('keydown', handle, true);
    return () => window.removeEventListener('keydown', handle, true);
  });

  return (
    <div className="modal-backdrop" onMouseDown={onClose}>
      <section className="panel inventory-panel" role="dialog" aria-modal="true"
        aria-labelledby="inventory-title" onMouseDown={e => e.stopPropagation()}>
        <h2 id="inventory-title">Инвентарь</h2>
        {view.status === 'loading' && <p>Загрузка инвентаря…</p>}
        {view.status === 'error' && <p className="form-error" role="alert">{view.message}</p>}
        {inventory && <>
          <div className="inventory-selection equipped">
            {hand && <img width="40" height="40" src={hand.icon} alt="" />}
            <strong>{hand?.name ?? 'Рука свободна'}</strong>
            {hand && <button id="stow" type="button" disabled={busy} onClick={() => void change(-1)}>Убрать</button>}
          </div>
          {error && <small role="alert">{error}</small>}
          <div className="inventory-grid">
            {Array.from({ length: inventory.capacity }, (_, index) => {
              const slot = occupied.get(index);
              const icon = slot && itemIconUrl(slot.item.iconKey);
              const name = slot?.item.name ?? 'Пусто';
              return (
                <button key={index} type="button" className="inventory-cell"
                  aria-label={`${index + 1}. ${name}`} aria-pressed={selected === index}
                  title={[name, slot?.item.description].filter(Boolean).join('\n')}
                  onClick={() => { select(index); showMenu(false); setError(''); }}>
                  {icon ? <img src={icon} alt="" /> : slot?.item.name}
                  {slot && slot.quantity > 1 && <span className="inventory-count">{slot.quantity}</span>}
                </button>
              );
            })}
          </div>
          <div className="inventory-selection">
            <strong aria-live="polite">{current?.item.name ?? 'Пустая ячейка'}</strong>
            {tool && canPlace && <button type="button" disabled={busy} onClick={() => onPlace(current)}>Разместить · Enter</button>}
            {tool ? <button type="button" disabled={busy} onClick={() => void change(selected)}>Взять в руку · E</button> :
            <button type="button" disabled={!canPlace} aria-expanded={menu && canPlace}
              onClick={() => showMenu(!menu)}>Действия · E ▾</button>}
            {menu && canPlace && <div className="item-actions">
              <button type="button" onClick={() => onPlace(current)}>Разместить · E</button>
            </div>}
          </div>
          {tool && <small>{current?.item.description}</small>}
          <small>Стрелки или мышь — выбор · Esc — назад</small>
        </>}
        <button type="button" onClick={onClose}>Закрыть</button>
      </section>
    </div>
  );
}
