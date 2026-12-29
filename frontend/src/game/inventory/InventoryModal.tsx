import { Hotbar, hotkey, type useHotbar } from './Hotbar';
import { isEnter, modified, useDialogFocus } from '../ui/dialogFocus';
import { useEffect, useRef, useState } from 'react';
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
  hotbar?: ReturnType<typeof useHotbar>;
  initialIndex?: number;
  onClose: () => void;
  onEquip?: (index: number, version: number) => Promise<string | undefined>;
  onPlace: (slot: InventorySlot) => void;
};

export function InventoryModal({ view, hotbar, initialIndex = 0, onClose, onPlace, onEquip }: InventoryModalProps) {
  const dialog = useDialogFocus<HTMLElement>();
  const stow = useRef<HTMLButtonElement>(null);
  const grid = useRef<HTMLDivElement>(null);
  const changing = useRef(false);
  const inventory = view.status === 'ready' ? view.inventory : null;
  const [selected, select] = useState(initialIndex);
  const [menu, showMenu] = useState(false);
  const occupied = new Map(inventory?.slots.map(slot => [slot.index, slot]));
  const current = occupied.get(selected);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const hand = heldItem(inventory?.mainHand);
  const tool = heldItem(current?.item.slug);
  async function change(index: number) {
    if (!inventory || changing.current || !onEquip) return;
    changing.current = true;
    showMenu(false);
    setBusy(true);
    setError('');
    try { setError(await onEquip(index, inventory.bagVersion) ?? ''); }
    finally {
      changing.current = false;
      setBusy(false);
      if (dialog.current && !dialog.current.contains(document.activeElement)) focusCell(selected);
    }
  }
  const canPlace = current && isPlaceable(current.item.slug);

  useEffect(() => {
    if (view.status === 'ready') focusCell(selected);
  }, [view.status, selected]);

  function focusCell(index: number) {
    grid.current?.querySelectorAll('button')[index]?.focus();
  }

  useEffect(() => {
    function handle(event: KeyboardEvent) {
      if (modified(event)) return;
      const code = event.code;
      const inHand = !!hand && document.activeElement === stow.current;
      const index = hotkey(event);
      if (index >= 0 && hotbar && inventory && !menu && !changing.current) {
        hotbar.bind(index, inHand ? inventory.mainHand : current?.item.slug);
      } else if (code === 'Escape') {
        if (menu) {
          showMenu(false);
          focusCell(selected);
        } else onClose();
      } else if (code === 'KeyQ') {
        if (!event.repeat && hand) void change(-1);
      } else if (code.startsWith('Arrow')) {
        if (!menu && inventory) {
          if (code === 'ArrowUp' && selected < 5 && hand) stow.current?.focus();
          else {
            const next = inHand ? selected : moveIndex(selected, code, inventory.capacity, 5);
            select(next);
            focusCell(next);
          }
        }
      } else if (code === 'KeyE' || isEnter(code)) {
        // Enter on a footer button must activate that button, never a different slot action.
        if (isEnter(code) && !inHand && event.target instanceof window.HTMLButtonElement &&
            !grid.current?.contains(event.target)) return;
        if (!event.repeat && !changing.current) {
          if (inHand) void change(-1);
          else if (isEnter(code) && canPlace && tool) onPlace(current);
          else if (tool) void change(selected);
          else if (canPlace) {
            if (menu) onPlace(current);
            else showMenu(true);
          }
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
      <section ref={dialog} className="panel inventory-panel" role="dialog" aria-modal="true"
        aria-labelledby="inventory-title" onMouseDown={e => e.stopPropagation()}>
        <h2 id="inventory-title">Инвентарь</h2>
        {view.status === 'loading' && <p>Загрузка инвентаря…</p>}
        {view.status === 'error' && <p className="form-error" role="alert">{view.message}</p>}
        {inventory && <>
          <div className="inventory-selection equipped">
            {hand && <img width="40" height="40" src={hand.icon} alt="" />}
            <strong aria-live="polite">{hand?.name ?? 'Рука свободна'}</strong>
            {hand && <button ref={stow} id="stow" type="button" disabled={busy} onClick={() => void change(-1)}>Убрать · Q</button>}
          </div>
          {error && <small role="alert">{error}</small>}
          <div ref={grid} className="inventory-grid">
            {Array.from({ length: inventory.capacity }, (_, index) => {
              const slot = occupied.get(index);
              const icon = slot && itemIconUrl(slot.item.iconKey);
              const name = slot?.item.name ?? 'Пусто';
              return (
                <button key={index} type="button" className="inventory-cell"
                  tabIndex={selected === index ? 0 : -1} data-entry=""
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
            <button type="button" disabled={busy || !canPlace} aria-expanded={menu && canPlace}
              onClick={() => showMenu(!menu)}>Действия · E ▾</button>}
            {menu && canPlace && <div className="item-actions">
              <button type="button" onClick={() => onPlace(current)}>Разместить · E</button>
            </div>}
          </div>
          {current?.item.description && <small>{current.item.description}</small>}
          {hotbar && <>
            <small>1–0 — назначить · повторно — снять</small>
            <Hotbar assign slots={hotbar.slots} bag={inventory} activate={i => {
              if (!busy && !menu) hotbar.bind(i, current?.item.slug);
            }} />
          </>}
          <small>Стрелки — выбор · Tab — кнопки · Esc — назад</small>
        </>}
        <button type="button" onClick={onClose}>Закрыть</button>
      </section>
    </div>
  );
}
