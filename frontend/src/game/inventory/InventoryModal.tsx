import { useEffect, useState } from 'react';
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
  onPlace: (slot: InventorySlot) => void;
};

export function InventoryModal({ view, onClose, onPlace }: InventoryModalProps) {
  const inventory = view.status === 'ready' ? view.inventory : null;
  const [selected, select] = useState(0);
  const [menu, showMenu] = useState(false);
  const occupied = new Map(inventory?.slots.map(slot => [slot.index, slot]));
  const current = occupied.get(selected);
  const canPlace = current && isPlaceable(current.item.slug);

  useEffect(() => {
    function handle(event: KeyboardEvent) {
      const code = event.code;
      if (code === 'Escape' && menu) {
        showMenu(false);
      } else if (code.startsWith('Arrow')) {
        if (!menu && inventory) select(moveIndex(selected, code, inventory.capacity, 5));
      } else if (code === 'KeyE' || code === 'Enter') {
        if (canPlace && !event.repeat) {
          if (menu) onPlace(current);
          else showMenu(true);
        }
      } else return;
      event.preventDefault();
      event.stopImmediatePropagation();
    }
    window.addEventListener('keydown', handle, true);
    return () => window.removeEventListener('keydown', handle, true);
  }, [selected, current, inventory, menu, canPlace, onPlace]);

  return (
    <div className="modal-backdrop" onMouseDown={onClose}>
      <section className="panel inventory-panel" role="dialog" aria-modal="true"
        aria-labelledby="inventory-title" onMouseDown={e => e.stopPropagation()}>
        <h2 id="inventory-title">Инвентарь</h2>
        {view.status === 'loading' && <p>Загрузка инвентаря…</p>}
        {view.status === 'error' && <p className="form-error" role="alert">{view.message}</p>}
        {inventory && <>
          <div className="inventory-grid">
            {Array.from({ length: inventory.capacity }, (_, index) => {
              const slot = occupied.get(index);
              const icon = slot && itemIconUrl(slot.item.iconKey);
              const name = slot?.item.name ?? 'Пусто';
              return (
                <button key={index} type="button" className="inventory-cell"
                  aria-label={`${index + 1}. ${name}`} aria-pressed={selected === index}
                  title={[name, slot?.item.description].filter(Boolean).join('\n')}
                  onClick={() => { select(index); showMenu(false); }}>
                  {icon ? <img src={icon} alt="" /> : slot?.item.name}
                  {slot && slot.quantity > 1 && <span className="inventory-count">{slot.quantity}</span>}
                </button>
              );
            })}
          </div>
          <div className="inventory-selection">
            <strong aria-live="polite">{current?.item.name ?? 'Пустая ячейка'}</strong>
            <button type="button" disabled={!canPlace} aria-expanded={menu && canPlace}
              onClick={() => showMenu(!menu)}>Действия · E ▾</button>
            {menu && canPlace && <div className="item-actions">
              <button type="button" onClick={() => onPlace(current)}>Разместить · E</button>
            </div>}
          </div>
          <small>Стрелки или мышь — выбор · Esc — назад</small>
        </>}
        <button type="button" onClick={onClose}>Закрыть</button>
      </section>
    </div>
  );
}
