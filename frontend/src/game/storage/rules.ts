import { moveIndex } from '../placement/rules';
import type { Position } from '../map/position';
import type { Inventory, InventorySlot } from '../inventory/types';

export const interactionMapChanged = 'interactionMapChanged';

export const storageOpen = 'storageOpen';
export const storageChanged = 'storageChanged';
export const chestID = ({x, y}: Position) => `${x},${y}`;

export function nearbyChests(x: number, y: number, feature: (x: number, y: number) => string | null) {
  return [[0, -1], [1, 0], [0, 1], [-1, 0]].map(([dx, dy]) => ({x: x + dx, y: y + dy}))
    .filter(c => feature(c.x, c.y) === 'chest');
}

// One free slot can hold a whole source stack. Otherwise count compatible space.
export function availableSpace(destination: Inventory, slot: InventorySlot) {
  if (destination.slots.length < destination.capacity) return slot.quantity;
  return destination.slots.reduce((sum, other) =>
    other.item.id === slot.item.id ? sum + other.item.maxStack - other.quantity : sum, 0);
}


// The two five-column panels share a horizontal boundary on every row.
export function moveStorageSelection(panel: number, index: number, code: string, views: Inventory[]) {
  const columns = 5;
  const column = index % columns;
  if (panel === 0 && code === 'ArrowRight' && column === columns - 1) {
    const first = index - column;
    if (first < (views[1]?.capacity ?? 0)) return { panel: 1, index: first };
  }
  if (panel === 1 && code === 'ArrowLeft' && column === 0) {
    const last = index + columns - 1;
    if (last < (views[0]?.capacity ?? 0)) return { panel: 0, index: last };
  }
  return { panel, index: moveIndex(index, code, views[panel]?.capacity ?? 0, columns) };
}
