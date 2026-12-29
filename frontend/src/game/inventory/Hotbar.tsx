import { useEffect, useState } from 'react';
import { modified } from '../ui/dialogFocus';
import { heldItem } from '../visual/heldItems';
import { itemIconUrl } from './icons';
import { isPlaceable } from '../world/features';
import type { Inventory } from './types';

const digits = '1234567890';
type Bindings = string[];

export function hotkey(event: KeyboardEvent) {
  if (event.defaultPrevented || event.repeat || modified(event) || event.shiftKey ||
      !/^(Digit|Numpad)\d$/.test(event.code)) return -1;
  return digits.indexOf(event.code.slice(-1));
}

function load(key: string): Bindings {
  try {
    const data = JSON.parse(window.localStorage.getItem(key) ?? 'null');
    if (Array.isArray(data) && data.length === digits.length && data.every(v => typeof v === 'string')) return data;
  } catch { /* Storage can be disabled or contain invalid JSON. */ }
  return Array(digits.length).fill('');
}

export function useHotbar(game?: string, player?: string) {
  const key = 'valley.hotbar.' + JSON.stringify([game, player]);
  const [state, setState] = useState(() => ({ key, slots: load(key) }));
  if (key !== state.key) setState({ key, slots: load(key) });
  function bind(index: number, slug = '') {
    const slots = state.slots.map((old, i) => {
      if (index === i) return old === slug ? '' : slug;
      return old === slug ? '' : old;
    });
    setState({ key, slots });
    try { window.localStorage.setItem(key, JSON.stringify(slots)); }
    catch { /* Keep the current session usable without storage. */ }
  }
  return { slots: state.slots, bind };
}

export function quickAction(bag: Inventory, slug: string) {
  if (!slug) return;
  if (bag.mainHand === slug) return { kind: 'equip', index: -1 } as const;
  const slot = bag.slots.find(s => s.item.slug === slug);
  if (!slot) return;
  if (heldItem(slug)) return { kind: 'equip', index: slot.index } as const;
  if (isPlaceable(slug)) return { kind: 'place', slot } as const;
  return { kind: 'inspect', index: slot.index } as const;
}

type Props = {
  slots: Bindings;
  bag: Inventory;
  assign?: boolean;
  activate: (index: number) => void;
};

export function Hotbar({ slots, bag, assign, activate }: Props) {
  useEffect(() => {
    if (assign) return;
    function keydown(event: KeyboardEvent) {
      const i = hotkey(event);
      if (i < 0 || (event.target instanceof window.HTMLElement &&
          event.target.closest('input,textarea,select,[contenteditable]'))) return;
      activate(i);
    }
    window.addEventListener('keydown', keydown);
    return () => window.removeEventListener('keydown', keydown);
  }, [activate, assign]);

  return <div role="group" className="hotbar" aria-label="Быстрый доступ">
    {slots.map((slug, i) => {
      const hand = slug && slug === bag.mainHand ? heldItem(slug) : undefined;
      const item = bag.slots.find(s => s.item.slug === slug)?.item;
      const icon = hand?.icon ?? (item && itemIconUrl(item.iconKey));
      const name = hand?.name ?? item?.name;
      return <button type="button" key={i} className="inventory-cell" tabIndex={-1}
        aria-keyshortcuts={digits[i]} aria-label={digits[i] + '. ' + (name ?? 'Пусто')}
        title={name ?? 'Пусто'} aria-pressed={!!hand} disabled={!assign && !name}
        onClick={() => activate(i)}>
        {icon ? <img src={icon} alt="" /> : name}
      </button>;
    })}
  </div>;
}
