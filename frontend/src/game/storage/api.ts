import type { Inventory, InventorySlot } from '../inventory/types';

async function request<T>(url: string, body?: object): Promise<T> {
  const response = await fetch(url, {
    method: body ? 'POST' : 'GET',
    body: body && JSON.stringify(body),
    headers: body && { 'Content-Type': 'application/json' },
    credentials: 'include',
    cache: 'no-store',
    signal: AbortSignal.timeout(10000),
  });
  const data = await response.json();
  if (!response.ok) throw new Error(data?.error?.message ?? 'Не удалось обновить содержимое');
  return data;
}

export function readContainer(gameId: string, key: string) {
  const path = key === 'bag' ? 'inventory' : 'chests/' + key.replace(',', '/');
  return request<Inventory>(`/api/games/${encodeURIComponent(gameId)}/${path}`);
}

export function transfer(gameId: string, from: string, to: string, slot: InventorySlot, quantity: number) {
  return request<{bag?: Inventory}>(`/api/games/${encodeURIComponent(gameId)}/actions/transfer`, {
    from, to, slot: slot.index, itemId: slot.item.id, quantity, expected: slot.quantity,
  });
}
