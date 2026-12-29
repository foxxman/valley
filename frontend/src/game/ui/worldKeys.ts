import { placementKey } from '../placement/rules';
import { storageOpen } from '../storage/rules';
import { guideOpen, isPlayPaused, menuOpen } from './pause';

const walkKeys = new Set(['KeyW', 'KeyA', 'KeyS', 'KeyD', 'ArrowUp', 'ArrowLeft', 'ArrowDown', 'ArrowRight']);

function ignored(event: KeyboardEvent) {
  return event.defaultPrevented || event.repeat || event.isComposing ||
    event.ctrlKey || event.metaKey || event.altKey;
}

// Phaser's JustDown clears on keyup. A short press may start and end
// between frames. Open menus immediately and resolve world targets on update.
export function worldKeys(
  registry: { get(key: string): unknown },
  menus: { onMenu?(): void; onGuide?(): void; onToggleInventory(): void; onToggleCraft(): void },
) {
  let pending: 'wake' | 'hand-thresh' | 'collect' | 'use' | 'dismantle' | 'sit' | 'sleep' | 'bed' | 'talk' | undefined;
  // Observe before Phaser captures movement keys. Never consume the press:
  // a held direction should start moving once the server confirms standing.
  function wakeOnMove(event: KeyboardEvent) {
    if (!ignored(event) && walkKeys.has(event.code) && !isPlayPaused(registry)) pending = 'wake';
  }
  function keydown(event: KeyboardEvent) {
    if (ignored(event)) return;
    if (registry.get(guideOpen) || registry.get('personOpen') || registry.get(menuOpen) || registry.get(storageOpen) || registry.get(placementKey)) return;
    if ((event.code === 'KeyJ' || event.code === 'Escape') && !isPlayPaused(registry)) {
      pending = undefined;
      event.preventDefault();
      if (event.code === 'Escape') menus.onMenu?.();
      else menus.onGuide?.();
    } else if (!isPlayPaused(registry) && (event.code === 'KeyH' || event.code === 'KeyG')) {
      pending = event.code === 'KeyH' ? 'hand-thresh' : 'collect';
    } else if (!isPlayPaused(registry) && (event.code==='KeyB'||event.code==='KeyT')){
      pending=event.code==='KeyB'?'bed':'talk';
    } else if (event.code === 'KeyI' || event.code === 'KeyF') {
      pending = undefined;
      if (event.code === 'KeyI') menus.onToggleInventory();
      else menus.onToggleCraft();
    } else if (!isPlayPaused(registry) && (event.code === 'KeyC' || event.code === 'KeyZ')) {
      pending = event.code === 'KeyC' ? 'sit' : 'sleep';
    } else if (!isPlayPaused(registry) && (event.code === 'KeyE' || event.code === 'KeyX')) {
      pending = event.code === 'KeyE' ? 'use' : 'dismantle';
    }
  }
  function takeAction() {
    const action = pending;
    pending = undefined;
    return isPlayPaused(registry) ? undefined : action;
  }
  return { keydown, wakeOnMove, takeAction };
}
