import { useCallback, useEffect, useMemo, useState } from 'react';
import { loadInventory } from './api';
import type { InventoryView } from './InventoryModal';
import type { Inventory } from './types';

// The session owns responses, even after the menu initiating a write is gone.
// A different player or game gets a new lifetime and an independent version.
export function useInventory(gameId?: string, playerId?: string) {
  const [view, setView] = useState<InventoryView>({ status: 'loading' });
  const session = useMemo(() => ({ active: false, retry: 0 }), [gameId, playerId]);
  const replaceInventory = useCallback((bag: Inventory) => {
    if (!session.active) return;
    setView(current => {
      if (current.status === 'ready' && current.inventory.bagVersion >= bag.bagVersion) return current;
      const inventory: Inventory = { bagVersion: bag.bagVersion, capacity: bag.capacity, slots: bag.slots ?? [] };
      if (bag.mainHand) inventory.mainHand = bag.mainHand;
      return { status: 'ready', inventory };
    });
  }, [session]);

  const refreshInventory = useCallback(async function refresh() {
    if (!gameId || !playerId || !session.active) return;
    const result = await loadInventory(gameId);
    if (!session.active) return;
    window.clearTimeout(session.retry);
    if (result.ok) {
      replaceInventory(result.data);
      return;
    }
    setView(current => current.status === 'ready' ? current : { status: 'error', message: result.message });
    if (result.code === 'unknown') session.retry = window.setTimeout(refresh, 5000);
  }, [gameId, playerId, session, replaceInventory]);

  useEffect(() => {
    session.active = true;
    setView({ status: 'loading' });
    void refreshInventory();
    return () => {
      session.active = false;
      window.clearTimeout(session.retry);
    };
  }, [session, refreshInventory]);
  return { inventory: view, replaceInventory, refreshInventory };
}
