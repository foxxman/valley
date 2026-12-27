import { inventoryErrorMessage } from './messages';
import type { Inventory, InventoryErrorCode, InventoryResult } from './types';

const knownCodes: Record<string, InventoryErrorCode> = {
  game_not_found: 'game_not_found',
  bag_full: 'bag_full',
  invalid_equipment: 'invalid_equipment',
  unauthorized: 'unauthorized',
};

type ErrorPayload = {
  error?: {
    code?: string;
  };
};

export function loadInventory(gameId: string): Promise<InventoryResult<Inventory>> {
  return send(`/api/games/${encodeURIComponent(gameId)}/inventory`);
}

export function equip(gameId: string, index: number, bagVersion: number) {
  return send(`/api/games/${encodeURIComponent(gameId)}/equipment/main-hand`, {
    method: 'PUT', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ index, bagVersion }),
  });
}

async function send(url: string, options?: RequestInit): Promise<InventoryResult<Inventory>> {
  let response: Response;
  try {
    response = await fetch(url, { ...options, credentials: 'include', cache: 'no-store', signal: AbortSignal.timeout(10000) });
  } catch {
    return { ok: false, status: 0, code: 'unknown', message: inventoryErrorMessage.unknown };
  }
  const payload = (await response.json().catch(() => null)) as Inventory | ErrorPayload | null;
  if (!response.ok || !payload || isErrorPayload(payload) || !Array.isArray(payload.slots)) {
    const rawCode = isErrorPayload(payload) ? payload.error?.code : undefined;
    const code = (rawCode && knownCodes[rawCode]) || 'unknown';
    return {
      ok: false,
      status: response.status,
      code,
      message: inventoryErrorMessage[code],
    };
  }
  return { ok: true, data: payload };
}

function isErrorPayload(value: unknown): value is ErrorPayload {
  return typeof value === 'object' && value !== null && 'error' in value;
}
